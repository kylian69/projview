import Foundation

/// Lit le résumé en lecture seule, l'enregistre dans l'App Group et note
/// chaque tentative dans le journal. Utilisé par l'application (bouton,
/// réveil en arrière-plan) et, plus tard, par la variante réseau du widget.
struct SummaryClient {
    var store = SummaryStore()
    var secrets = SecretStore()
    var log = EventLog()
    var session: URLSession = .shared
    /// Délai court : un réveil en arrière-plan dure peu (une trentaine de s).
    var timeout: TimeInterval = 10

    enum FetchError: LocalizedError {
        case noURL, status(Int), tooLarge(Int)
        var errorDescription: String? {
            switch self {
            case .noURL: "adresse du résumé non réglée"
            case .status(let c): "réponse HTTP \(c)"
            case .tooLarge(let n): "résumé de \(n) octets, au-delà de \(Summary.maxBytes)"
            }
        }
    }

    @discardableResult
    func fetch(from source: LogEntry.Source) async throws -> Summary {
        let start = Date()
        do {
            guard let url = store.summaryURL else { throw FetchError.noURL }
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData,
                                 timeoutInterval: timeout)
            req.setValue("application/json", forHTTPHeaderField: "Accept")
            let secret = secrets.read()
            if let secret {
                req.setValue("Bearer \(secret)", forHTTPHeaderField: "Authorization")
            }
            let (data, resp) = try await session.data(for: req)
            let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
            guard (200..<300).contains(code) else { throw FetchError.status(code) }
            let summary = try Summary.decoder.decode(Summary.self, from: data)
            try store.save(data)
            store.lastFetch = .now
            store.lastError = nil
            let ms = Int(Date().timeIntervalSince(start) * 1000)
            log.append(source, "résumé reçu : \(summary.sessions.count) sessions, "
                       + "\(data.count) o, \(ms) ms, "
                       + (secret == nil ? "sans secret" : "avec secret")
                       + (data.count >= Summary.maxBytes ? " (au-delà de 4 Ko)" : ""))
            return summary
        } catch {
            // Message d'erreur seul : ni en-têtes ni secret dans le journal.
            let msg = (error as? LocalizedError)?.errorDescription ?? error.localizedDescription
            store.lastError = msg
            log.append(source, "échec : \(msg)")
            throw error
        }
    }
}
