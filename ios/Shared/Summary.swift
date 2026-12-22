import Foundation

/// Résumé lu sur la future API en lecture seule (`GET /api/mobile/summary`,
/// nom à fixer). Il doit rester sous 4 Ko pour tenir dans l'état d'une
/// Live Activity (limite d'ActivityKit). Champs JSON en snake_case, comme le
/// reste de l'API projview ; dates en RFC 3339.
struct Summary: Codable, Equatable {
    /// Heure à laquelle le serveur a produit le résumé.
    var generatedAt: Date
    /// Sessions à traiter, même calcul que le badge du serveur : attente,
    /// erreur, et limite d'usage sans reprise prévue ou à la reprise annulée.
    var waiting: Int
    /// Sessions ouvertes (ni fermées ni silencieuses).
    var active: Int
    /// Sessions retenues pour l'iPhone, les plus utiles d'abord.
    var sessions: [SessionSummary]

    /// Nombre maximal de sessions envoyées, pour tenir sous 4 Ko.
    static let maxSessions = 8
    /// Limite d'ActivityKit pour l'état d'une Live Activity.
    static let maxBytes = 4096
}

struct SessionSummary: Codable, Equatable, Hashable, Identifiable {
    var id: String
    var agent: Agent
    var project: String
    /// Branche de la copie de travail, envoyée pour un worktree seulement.
    var branch: String? = nil
    var state: SessionState
    /// Motif d'attente (`permission`, `input`…) quand `state == .waiting`.
    var waitingKind: String?
    /// Remplissage du contexte, en pourcentage (absent si inconnu).
    var contextPct: Double?
    var tokens: Int?
    /// Coût équivalent API ; jamais fourni pour Codex (D41).
    var costUsd: Double?
    var startedAt: Date
    var lastEventAt: Date
    /// Reprise prévue après une limite d'usage (D32).
    var resumeAt: Date?
    /// Fin de la limite d'usage, quand aucune reprise n'est prévue ou en plus
    /// de la reprise.
    var limitedUntil: Date? = nil
    var pinned: Bool
    /// Identifiant Remote Control d'une session Claude (phase 13). Le nom
    /// compte : le décodeur transforme `remote_id` en `remoteId`, et un champ
    /// `remoteID` resterait vide sans erreur.
    var remoteId: String? = nil
}

enum Agent: String, Codable, Equatable, Hashable {
    case claude, codex
}

/// États d'une session, mêmes valeurs que le serveur. Une valeur inconnue
/// (ajoutée plus tard côté serveur) devient `.unknown` au lieu d'échouer.
enum SessionState: String, Codable, Equatable, Hashable {
    case working, waiting, idle, error, limited, silent, closed, unknown

    init(from decoder: Decoder) throws {
        let raw = try decoder.singleValueContainer().decode(String.self)
        self = SessionState(rawValue: raw) ?? .unknown
    }
}

extension Summary {
    static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.keyDecodingStrategy = .convertFromSnakeCase
        d.dateDecodingStrategy = .custom { decoder in
            let value = try decoder.singleValueContainer()
            let raw = try value.decode(String.self)
            let format = Date.ISO8601FormatStyle(includingFractionalSeconds: raw.contains("."))
            guard let date = try? format.parse(raw) else {
                throw DecodingError.dataCorruptedError(in: value, debugDescription: "Date RFC 3339 invalide")
            }
            return date
        }
        return d
    }()

    static let encoder: JSONEncoder = {
        let e = JSONEncoder()
        e.keyEncodingStrategy = .convertToSnakeCase
        e.dateEncodingStrategy = .iso8601
        e.outputFormatting = [.sortedKeys]
        return e
    }()
}
