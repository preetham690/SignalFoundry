# SignalFoundry

### Evidence-driven intelligence for discovering software opportunities.

SignalFoundry is an open-source research intelligence platform that discovers overlooked software problems by analyzing real-world technical discussions across developer communities.

Instead of generating generic startup ideas, it collects actual evidence from GitHub, Hacker News, and Stack Exchange, identifies recurring pain points, correlates related discussions, and produces traceable software opportunity hypotheses with AI-assisted analysis.

## Core Features

- **Multi-source Research:** Collect technical discussions from GitHub, Hacker News, and Stack Exchange.
- **Problem Detection:** Identify developer complaints, feature requests, workflow inefficiencies, and missing capabilities.
- **Evidence Clustering:** Group related technical problems using similarity-based analysis.
- **Cross-source Correlation:** Investigate whether problems appear across independent developer communities.
- **LLM-assisted Analysis:** Generate structured opportunity hypotheses using configurable language-model providers.
- **Competitor Research:** Record evidence-backed competitor findings.
- **Evidence Traceability:** Link opportunity hypotheses to original discussions and source documents.
- **Research Dashboard:** Explore research scans, evidence, opportunity clusters, and validation progress.

## Architecture

```text
             SignalFoundry
                   |
          Next.js Frontend
                   |
              Go REST API
                   |
          Research Job Queue
                   |
          Source Collection
          /       |       \
       GitHub   HackerNews  StackExchange
          \       |       /
           Evidence Storage
                   |
          Problem Classification
                   |
          Similarity Clustering
                   |
          Cross-source Correlation
                   |
          LLM-assisted Analysis
                   |
          Opportunity Validation
                   |
          Research Dashboard
```

## Technology Stack

| Component | Technology |
|---|---|
| Frontend | Next.js 16, React 19 |
| Language | TypeScript |
| Styling | Tailwind CSS |
| Backend | Go |
| Database | SQLite |
| APIs | GitHub REST API |
| External Sources | Hacker News Algolia API, Stack Exchange API |
| AI Integration | Configurable LLM provider |
| Job Processing | Background research pipeline |

## Project Structure

```text
SignalFoundry/
├── backend/
│   ├── cmd/
│   └── internal/
│       ├── api/
│       ├── database/
│       ├── github/
│       ├── jobs/
│       ├── llm/
│       ├── models/
│       ├── research/
│       └── source/
└── frontend/
    ├── public/
    └── src/
        ├── app/
        ├── components/
        └── lib/
```

## Research Integrity

SignalFoundry is designed around evidence traceability and transparent analysis.

- Original source material is preserved.
- AI-generated hypotheses are distinguished from observed facts.
- Similarity matches are not automatically treated as independent corroboration.
- Technical opportunity signals are kept separate from market validation.
- Developer discussions alone do not establish willingness to pay or product-market fit.

## Project Status

Active development. The platform currently implements GitHub research, external source adapters, evidence extraction, problem clustering, cross-source correlation, opportunity generation, and validation workflows.

## License

License to be determined.