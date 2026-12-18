import Foundation

extension Summary {
    /// Résumé fictif pour la galerie de widgets et les aperçus.
    static var preview: Summary {
        let now = Date.now
        func s(_ id: String, _ agent: Agent, _ project: String, _ state: SessionState,
               pct: Double?, cost: Double?, resume: Date? = nil, pinned: Bool = false) -> SessionSummary {
            SessionSummary(id: id, agent: agent, project: project, state: state,
                           waitingKind: state == .waiting ? "permission" : nil,
                           contextPct: pct, tokens: 182_000, costUsd: cost,
                           startedAt: now.addingTimeInterval(-3_600), lastEventAt: now,
                           resumeAt: resume, pinned: pinned)
        }
        return Summary(generatedAt: now, waiting: 1, active: 4, sessions: [
            s("a1", .claude, "projview", .waiting, pct: 42, cost: 1.84),
            s("a2", .codex, "homelab_infra", .working, pct: 67, cost: nil, pinned: true),
            s("a3", .claude, "programmesenclair", .limited, pct: 88, cost: 4.10,
              resume: now.addingTimeInterval(5_400)),
            s("a4", .claude, "cerveau", .idle, pct: 12, cost: 0.22),
        ])
    }
}
