<script setup lang="ts">
import { vImageReveal } from '../../composables/visualFeedback'
import { ArrowRight, Newspaper, Sparkles } from '@lucide/vue'
import type { ReportArticle } from '../../types/reports'
import { newsImage, publicationDate, webHref } from './presentation'

defineProps<{ opinions: ReportArticle[]; news: ReportArticle[] }>()
</script>

<template>
  <div class="report-editorial">
    <section class="report-panel report-opinions" aria-labelledby="report-opinions-title">
      <header class="report-panel-heading">
        <div class="report-heading-text">
          <Sparkles :size="24" aria-hidden="true" />
          <div>
            <h2 id="report-opinions-title">AI 观点精选</h2>
            <p>来自开发者和开源社区</p>
          </div>
        </div>
      </header>
      <ul v-if="opinions.length" class="report-opinion-list">
        <li v-for="article in opinions" :key="article.url">
          <div class="report-opinion-meta">
            <span class="report-source-mark" aria-hidden="true">{{ article.source.charAt(0).toUpperCase() }}</span>
            <span>{{ article.source }} · {{ publicationDate(article.published_at) }}</span>
          </div>
          <h3><component :is="webHref(article.url) ? 'a' : 'span'" :href="webHref(article.url)" target="_blank" rel="noopener noreferrer">{{ article.title }}</component></h3>
          <p>{{ article.summary }}</p>
        </li>
      </ul>
      <p v-else class="report-empty">本期暂无观点精选。</p>
    </section>

    <section class="report-panel report-news" aria-labelledby="report-news-title">
      <header class="report-panel-heading">
        <div class="report-heading-text">
          <Newspaper :size="24" aria-hidden="true" />
          <div>
            <h2 id="report-news-title">AI 资讯 · 本周精选</h2>
            <p>来自官方博客、研究机构与技术团队</p>
          </div>
        </div>
      </header>
      <ul v-if="news.length" class="report-news-list">
        <li v-for="article in news" :key="article.url">
          <component :is="webHref(article.url) ? 'a' : 'article'" :href="webHref(article.url)" target="_blank" rel="noopener noreferrer" class="report-news-card">
            <div class="report-news-picture">
              <img v-image-reveal v-if="newsImage(article.source)" :src="newsImage(article.source)" alt="" width="234" height="74" loading="lazy" />
              <Newspaper v-else :size="29" aria-hidden="true" />
            </div>
            <span class="report-news-body">
              <span class="report-news-source">{{ article.source }}</span>
              <strong>{{ article.title }}</strong>
              <span class="report-news-summary">{{ article.summary }}</span>
              <time :datetime="article.published_at">{{ publicationDate(article.published_at) }} <ArrowRight :size="12" aria-hidden="true" /></time>
            </span>
          </component>
        </li>
      </ul>
      <p v-else class="report-empty">本期暂无资讯精选。</p>
    </section>
  </div>
</template>
