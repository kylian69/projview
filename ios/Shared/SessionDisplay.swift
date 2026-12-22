import Foundation

/// Libellés et symboles communs à l'application, aux widgets et à la
/// Live Activity (texte court : les widgets sont petits).
extension SessionState {
    var label: String {
        switch self {
        case .working: "travaille"
        case .waiting: "attend"
        case .idle: "tour fini"
        case .error: "erreur"
        case .limited: "limite"
        case .silent: "silencieuse"
        case .closed: "fermée"
        case .unknown: "?"
        }
    }

    /// Symbole SF : lisible aussi en monochrome sur l'écran verrouillé.
    var symbol: String {
        switch self {
        case .working: "bolt.fill"
        case .waiting: "hand.raised.fill"
        case .idle: "checkmark.circle"
        case .error: "exclamationmark.triangle.fill"
        case .limited: "hourglass"
        case .silent: "moon.zzz"
        case .closed: "xmark.circle"
        case .unknown: "questionmark.circle"
        }
    }

    /// Ce qui demande une intervention de Kylian.
    var needsAction: Bool { self == .waiting || self == .error }
}

extension Agent {
    var label: String { self == .codex ? "Codex" : "Claude" }
    var symbol: String { self == .codex ? "chevron.left.forwardslash.chevron.right" : "sparkle" }
}

extension Summary {
    /// Sessions à afficher dans un widget : celles qui demandent une action
    /// d'abord, puis les épinglées, puis l'ordre du serveur.
    func displayed(limit: Int) -> [SessionSummary] {
        let ranked = sessions.enumerated().sorted { a, b in
            let ka = (a.element.state.needsAction ? 0 : 1, a.element.pinned ? 0 : 1, a.offset)
            let kb = (b.element.state.needsAction ? 0 : 1, b.element.pinned ? 0 : 1, b.offset)
            return ka < kb
        }
        return ranked.prefix(max(0, limit)).map(\.element)
    }

    /// Prochaine reprise après une limite (D32), pour un compte à rebours.
    func nextResume(after now: Date) -> Date? {
        sessions.compactMap(\.resumeAt).filter { $0 > now }.min()
    }

    /// Données trop vieilles pour être crues sans réserve.
    func isStale(at now: Date, after: TimeInterval = 15 * 60) -> Bool {
        now.timeIntervalSince(generatedAt) > after
    }
}

extension SessionSummary {
    var usageLabel: String {
        var parts = [String]()
        if let tokens { parts.append("\(tokens.formatted(.number.notation(.compactName))) tok") }
        if agent == .claude, let costUsd { parts.append(costUsd.formatted(.currency(code: "USD"))) }
        return parts.joined(separator: " · ")
    }

    var statusLabel: String {
        guard state == .waiting else { return state.label }
        return Self.waitingLabel(waitingKind)
    }

    /// Libellé du motif d'attente envoyé par le serveur ; toute valeur
    /// inconnue (ajoutée plus tard) donne un libellé générique.
    static func waitingLabel(_ kind: String?) -> String {
        switch kind {
        case "permission": "permission"
        case "input": "question"
        case "elicitation": "précision demandée"
        case "idle": "attend une réponse"
        default: "en attente"
        }
    }

    /// Projet, suivi de la branche pour un worktree.
    var title: String {
        guard let branch, !branch.isEmpty else { return project }
        return "\(project) · \(branch)"
    }

    /// Compte à rebours d'une limite d'usage : la reprise prévue (D32) si elle
    /// existe, sinon la fin de la limite, avec un libellé distinct.
    var countdown: Countdown? {
        if let resumeAt { return Countdown(date: resumeAt, isResume: true) }
        if let limitedUntil { return Countdown(date: limitedUntil, isResume: false) }
        return nil
    }

    struct Countdown: Equatable {
        let date: Date
        let isResume: Bool
        var label: String { isResume ? "Reprise dans" : "Fin de la limite dans" }
        var symbol: String { isResume ? "hourglass" : "clock.badge.exclamationmark" }
        var doneLabel: String { isResume ? "Échue" : "Levée" }
    }

    /// Chronomètre depuis le début seulement pour une session en cours depuis
    /// moins de 24 h ; sinon l'heure ou la date du dernier événement, plus
    /// parlante qu'un « 253:08:40 » pour une session au repos.
    func showsElapsed(at now: Date) -> Bool {
        [.working, .waiting, .error].contains(state) && now.timeIntervalSince(startedAt) < 24 * 3600
    }

    var percent: Int? { contextPct.map { Int(min(100, max(0, $0)).rounded()) } }
}

extension String {
    /// Première lettre en majuscule, le reste inchangé (« Tour fini »).
    var sentenceCased: String { prefix(1).uppercased() + dropFirst() }
}

extension Int {
    /// « 1 active », « 2 actives », « 0 active » (règle française).
    func counted(_ singular: String, _ plural: String) -> String {
        "\(self) " + (abs(self) >= 2 ? plural : singular)
    }
}
