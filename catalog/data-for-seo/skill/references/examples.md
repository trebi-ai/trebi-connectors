---
description: One example request for each group - SERP, keywords, Labs, backlinks, OnPage, domain, content, merchant, app, business, AI, and account.
---

# Examples for each group

The body of each request is a JSON array. See [Requests](requests.md). For the task sequence, see [Tasks](tasks.md).

```bash
# SERP: Google organic, live
data-for-seo-cli serp google organic live --variant advanced \
    --body '[{"keyword":"go programming","location_code":2840,"language_code":"en","device":"desktop"}]'

# SERP: YouTube video info, task sequence
data-for-seo-cli serp youtube video-info task post --body '[{"video_id":"dQw4w9WgXcQ"}]'
data-for-seo-cli serp youtube video-info task ready
data-for-seo-cli serp youtube video-info task get --variant advanced --id <id>

# Keyword search volume (Google Ads)
data-for-seo-cli keywords google-ads search-volume live \
    --body '[{"keywords":["ai","machine learning"],"location_code":2840,"language_code":"en"}]'

# DataForSEO Labs: related keywords (live only)
data-for-seo-cli labs google related-keywords \
    --body '[{"keyword":"seo tools","language_code":"en","location_code":2840,"limit":50}]'

# Backlinks: summary (live only)
data-for-seo-cli backlinks summary --body '[{"target":"example.com"}]'
data-for-seo-cli backlinks bulk-ranks --body '[{"targets":["a.com","b.com","c.com"]}]'

# OnPage: start a crawl, then get a summary
data-for-seo-cli onpage task-post --body '[{"target":"example.com","max_crawl_pages":100}]'
data-for-seo-cli onpage tasks-ready
data-for-seo-cli onpage summary --body '[{"id":"<task_id>"}]'

# OnPage: Lighthouse for one page, live
data-for-seo-cli onpage lighthouse live-json --body '[{"url":"https://example.com"}]'

# Domain technology stack (live)
data-for-seo-cli domain technologies domains-by-technology \
    --body '[{"technologies":["nextjs"],"limit":100}]'

# Content sentiment (live)
data-for-seo-cli content sentiment-analysis --body '[{"keyword":"new product launch"}]'

# Amazon ASIN
data-for-seo-cli merchant amazon asin task post \
    --body '[{"asin":"B08N5WRWNW","location_code":2840,"language_code":"en"}]'

# Google Play app info, task sequence
data-for-seo-cli app google app-info task post --body '[{"app_id":"com.google.android.youtube"}]'

# Trustpilot reviews
data-for-seo-cli business trustpilot reviews task post --body '[{"domain":"example.com","depth":50}]'

# LLM responses through ChatGPT
data-for-seo-cli ai llm-responses chat-gpt live --variant advanced \
    --body '[{"user_prompt":"List the top 5 SEO tools","model_name":"gpt-4o"}]'

# Account info and credits
data-for-seo-cli whoami | jq '.tasks[0].result[0].money.balance'
```
