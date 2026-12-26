import Foundation

enum FetchError: LocalizedError, Equatable {
    case address, token, credentials, missingAccess, network, untrustedLocal, invalid, size, cache, status(Int)

    var errorDescription: String? {
        switch self {
        case .address: "Adresse non autorisée pour cette compilation"
        case .token: "Jeton mobile manquant"
        case .credentials: "Identifiants invalides"
        case .missingAccess: "Réseau local indisponible, tunnel non configuré"
        case .network: "Connexion impossible ou délai dépassé"
        case .untrustedLocal: "Serveur local non reconnu"
        case .invalid: "Résumé invalide"
        case .size: "Résumé de 4 Ko ou plus"
        case .cache: "Enregistrement du résumé impossible"
        case .status(401): "HTTP 401 · jeton mobile refusé"
        case .status(404): "HTTP 404 · jeton mobile pas encore configuré sur le serveur"
        case .status(let code): "HTTP \(code)" + (code == 403 ? " · accès refusé" : "")
        }
    }
}

struct SummaryClient {
    struct Receipt {
        let summary: Summary
        let route: String
        let bytes: Int
        let milliseconds: Int
        var message: String {
            "\(route) · \(bytes) octets · \(summary.sessions.count.counted("session", "sessions")) · \(milliseconds) ms"
        }
    }

    var store = SummaryStore()
    var secrets = SecretStore()
    var log = EventLog()
    /// Fin de validité de l'app, transmise au serveur pour son rappel Discord.
    var expiry: Date? = AppExpiry.current
    static let expiryHeader = "X-Projview-App-Expires"
    var send: (URLRequest) async throws -> (Data, Int) = { try await live($0) }

    /// Requête réelle : ni cookies, ni cache, ni redirection, clé locale vérifiée.
    static func live(_ request: URLRequest,
                     delegate: SummarySessionDelegate = SummarySessionDelegate()) async throws -> (Data, Int) {
        let config = URLSessionConfiguration.ephemeral
        config.httpCookieStorage = nil
        config.urlCredentialStorage = nil
        config.urlCache = nil
        config.timeoutIntervalForResource = request.timeoutInterval
        let session = URLSession(configuration: config, delegate: delegate, delegateQueue: nil)
        defer { session.invalidateAndCancel() }
        do {
            let (data, response) = try await session.data(for: request)
            return (data, (response as? HTTPURLResponse)?.statusCode ?? 0)
        } catch {
            // Clé du serveur local refusée pendant la négociation TLS.
            if delegate.rejectedLocalServer { throw FetchError.untrustedLocal }
            throw error
        }
    }

    @discardableResult
    func fetch(from source: LogEntry.Source, trial: Connection? = nil) async throws -> Receipt {
        let start = Date()
        let settings = trial ?? Connection.saved(store, secrets)
        func read(tunnel: Bool) async throws -> Receipt {
            try Task.checkCancellation()
            let address = tunnel ? settings.tunnelURL : settings.localURL
            guard let url = URL(string: address) else { throw FetchError.address }
            var req = URLRequest(url: url, timeoutInterval: tunnel ? 8 : 2.5)
            req.setValue("application/json", forHTTPHeaderField: "Accept")
            if !settings.fixture {
                req.setValue("Bearer \(settings.bearer)", forHTTPHeaderField: "Authorization")
                if let expiry {
                    req.setValue(expiry.formatted(.iso8601), forHTTPHeaderField: Self.expiryHeader)
                }
            }
            if tunnel {
                req.setValue(settings.clientID, forHTTPHeaderField: "CF-Access-Client-Id")
                req.setValue(settings.clientSecret, forHTTPHeaderField: "CF-Access-Client-Secret")
            }
            let (data, status) = try await send(req)
            guard status == 200 else { throw FetchError.status(status) }
            guard data.count < Summary.maxBytes else { throw FetchError.size }
            guard let summary = try? Summary.decoder.decode(Summary.self, from: data),
                  summary.sessions.count <= Summary.maxSessions else { throw FetchError.invalid }
            try Task.checkCancellation()
            if trial == nil {
                do { try store.save(data) } catch { throw FetchError.cache }
                store.lastFetch = .now
                store.lastError = nil
            }
            let receipt = Receipt(summary: summary, route: tunnel ? "Tunnel" : "Réseau local",
                                  bytes: data.count, milliseconds: Int(Date().timeIntervalSince(start) * 1000))
            log.append(source, receipt.message)
            return receipt
        }

        do {
            try settings.validate()
            do { return try await read(tunnel: false) }
            catch {
                try Task.checkCancellation()
                let reason = error as? FetchError ?? .network
                if settings.fixture || [.cache, .status(401), .status(403), .status(404)].contains(reason) { throw reason }
                log.append(source, "Échec local · " + reason.localizedDescription)
                guard settings.hasAccess else {
                    throw reason == .network ? FetchError.missingAccess : reason
                }
                return try await read(tunnel: true)
            }
        } catch {
            if Task.isCancelled { throw CancellationError() }
            let safe = error as? FetchError ?? .network
            if trial == nil { store.lastError = safe.localizedDescription }
            log.append(source, "Échec · " + safe.localizedDescription)
            throw safe
        }
    }
}
