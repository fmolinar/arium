// ArticleCard is the opening post of a news discussion.
export default function ArticleCard({ article }) {
  return (
    <div className="flex flex-col gap-2 rounded-lg border border-accent-border bg-accent-bg/30 p-5">
      <p className="font-mono text-xs text-text">
        news · {article.source} · {new Date(article.publishedAt).toLocaleDateString()}
      </p>
      <h1 className="text-2xl leading-snug">
        <a href={article.url} target="_blank" rel="noreferrer" className="hover:text-accent">
          {article.title} ↗
        </a>
      </h1>
      {article.summary && <p className="text-sm text-text">{article.summary}</p>}
    </div>
  )
}
