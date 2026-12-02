package app

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/pathutil"
	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/store"
	"github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/internal/wa"
)

type mediaJob struct {
	chatJID string
	msgID   string
}

// mediaQueue holds the jobs that wait for a free worker. push never blocks.
type mediaQueue struct {
	mu   sync.Mutex
	jobs []mediaJob
	wake chan struct{}
}

func newMediaQueue() *mediaQueue {
	return &mediaQueue{wake: make(chan struct{}, 1)}
}

func (q *mediaQueue) push(j mediaJob) {
	q.mu.Lock()
	q.jobs = append(q.jobs, j)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// feed sends the queued jobs to out in order until ctx ends.
func (q *mediaQueue) feed(ctx context.Context, out chan<- mediaJob) {
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.mu.Unlock()
			select {
			case <-q.wake:
				continue
			case <-ctx.Done():
				return
			}
		}
		j := q.jobs[0]
		q.jobs[0] = mediaJob{}
		q.jobs = q.jobs[1:]
		q.mu.Unlock()
		select {
		case out <- j:
		case <-ctx.Done():
			return
		}
	}
}

func (a *App) ResolveMediaOutputPath(info store.MediaDownloadInfo, requested string) (string, error) {
	filename := mediaFilename(info)

	if strings.TrimSpace(requested) != "" {
		out := requested
		if !filepath.IsAbs(out) {
			if abs, err := filepath.Abs(out); err == nil {
				out = abs
			}
		}
		if st, err := os.Stat(out); err == nil && st.IsDir() {
			return filepath.Join(out, filename), nil
		}
		if strings.HasSuffix(out, string(os.PathSeparator)) {
			return filepath.Join(out, filename), nil
		}
		return out, nil
	}

	baseDir := filepath.Join(a.opts.StoreDir, "media", pathutil.SanitizeSegment(info.ChatJID), pathutil.SanitizeSegment(info.MsgID))
	if info.MediaType != "" {
		baseDir = filepath.Join(baseDir, pathutil.SanitizeSegment(info.MediaType))
	}
	if abs, err := filepath.Abs(baseDir); err == nil {
		baseDir = abs
	}
	return filepath.Join(baseDir, filename), nil
}

func mediaFilename(info store.MediaDownloadInfo) string {
	name := strings.TrimSpace(info.Filename)
	ext := ""
	if strings.TrimSpace(info.MimeType) != "" {
		if exts, err := mime.ExtensionsByType(info.MimeType); err == nil && len(exts) > 0 {
			ext = exts[0]
		}
	}

	if name == "" {
		base := "message-" + pathutil.SanitizeSegment(info.MsgID)
		if ext == "" {
			ext = ".bin"
		}
		return pathutil.SanitizeFilename(base + ext)
	}

	name = pathutil.SanitizeFilename(name)
	if ext != "" && filepath.Ext(name) == "" {
		name += ext
	}
	return name
}

func (a *App) runMediaWorkers(ctx context.Context, jobs <-chan mediaJob, workers int) (func(), error) {
	if workers <= 0 {
		workers = 2
	}
	if jobs == nil {
		return func() {}, nil
	}

	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Recover from panics to prevent a bad media job from crashing
			// the whole process (#52).
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(os.Stderr, "media worker panic (recovered): %v\n", r)
				}
			}()
			for {
				select {
				case <-ctx.Done():
					return
				case job := <-jobs:
					if strings.TrimSpace(job.chatJID) == "" || strings.TrimSpace(job.msgID) == "" {
						continue
					}
					if err := a.downloadMediaJob(ctx, job); err != nil {
						fmt.Fprintf(os.Stderr, "media download failed for %s/%s: %v\n", job.chatJID, job.msgID, err)
					}
				}
			}
		}()
	}

	stop := func() {
		cancel()
		wg.Wait()
	}
	return stop, nil
}

func (a *App) downloadMediaJob(ctx context.Context, job mediaJob) error {
	info, err := a.db.GetMediaDownloadInfo(job.chatJID, job.msgID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	if strings.TrimSpace(info.LocalPath) != "" {
		return nil
	}
	_, err = a.downloadMedia(ctx, info)
	return err
}

// downloadMedia downloads the file of info, stores its path, and returns
// the absolute path. A message with no download data gives "".
func (a *App) downloadMedia(ctx context.Context, info store.MediaDownloadInfo) (string, error) {
	if strings.TrimSpace(info.MediaType) == "" || strings.TrimSpace(info.DirectPath) == "" || len(info.MediaKey) == 0 {
		return "", nil
	}

	targetPath, err := a.ResolveMediaOutputPath(info, "")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0700); err != nil {
		return "", err
	}

	if _, err := a.wa.DownloadMediaToFile(ctx, info.DirectPath, info.FileEncSHA256, info.FileSHA256, info.MediaKey, info.FileLength, info.MediaType, "", targetPath); err != nil {
		return "", err
	}

	return targetPath, a.MarkMediaDownloaded(info, targetPath, time.Now().UTC())
}

// MarkMediaDownloaded stores the path of a downloaded file. A path inside
// the store folder is stored relative to it, so the folder can move.
func (a *App) MarkMediaDownloaded(info store.MediaDownloadInfo, path string, at time.Time) error {
	if rel, err := filepath.Rel(a.opts.StoreDir, path); err == nil && filepath.IsLocal(rel) {
		path = rel
	}
	return a.db.MarkMediaDownloaded(info.ChatJID, info.MsgID, path, at)
}

// MediaPath returns the absolute path of a stored media path.
func (a *App) MediaPath(stored string) string {
	if stored == "" || filepath.IsAbs(stored) {
		return stored
	}
	return filepath.Join(a.opts.StoreDir, stored)
}

// removeDownloadTemps deletes the download temp files that a crash left in
// the store folder.
func (a *App) removeDownloadTemps() {
	_ = filepath.WalkDir(a.opts.StoreDir, func(p string, d fs.DirEntry, err error) error { //nolint:errcheck // best effort
		if err != nil {
			return nil
		}
		if !d.IsDir() && strings.HasPrefix(d.Name(), wa.DownloadTempPrefix) {
			if rerr := os.Remove(p); rerr != nil {
				fmt.Fprintf(os.Stderr, "remove download temp file: %v\n", rerr)
			}
		}
		return nil
	})
}
