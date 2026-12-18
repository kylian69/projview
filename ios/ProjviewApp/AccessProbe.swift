import Foundation
import Network

/// Essais d'accès de l'étude 11.1 (étape 7) : réseau local, Cloudflare Access.
/// Chaque essai note dans le journal le réseau utilisé, le code HTTP, la
/// durée et, pour une redirection, l'hôte visé. Jamais de valeur de cookie
/// ni d'en-tête d'authentification.
enum AccessProbe {
    static let lanHealth = URL(string: "http://192.168.1.21:8090/api/health")!
    static let accessHealth = URL(string: "https://projview.lumero.fr/api/health")!
    static let accessHome = URL(string: "https://projview.lumero.fr/")!

    /// Wi-Fi, cellulaire, filaire ou aucun : lu une fois par `NWPathMonitor`.
    static func network() async -> String {
        await withCheckedContinuation { cont in
            let monitor = NWPathMonitor()
            monitor.pathUpdateHandler = { path in
                monitor.cancel()
                let kind: String
                if path.status != .satisfied { kind = "aucun réseau" }
                else if path.usesInterfaceType(.wifi) { kind = "Wi-Fi" }
                else if path.usesInterfaceType(.cellular) { kind = "cellulaire" }
                else if path.usesInterfaceType(.wiredEthernet) { kind = "filaire" }
                else { kind = "autre" }
                cont.resume(returning: kind)
            }
            monitor.start(queue: DispatchQueue(label: "projview.network"))
        }
    }

    /// Requête GET sans suivre les redirections, avec le stockage de cookies
    /// partagé de l'application (celui qu'utiliseraient le widget et le
    /// réveil en arrière-plan).
    @discardableResult
    static func probe(_ url: URL, label: String, log: EventLog = EventLog()) async -> String {
        let net = await network()
        let start = Date()
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData,
                             timeoutInterval: 8)
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        let line: String
        do {
            let (data, resp) = try await URLSession.shared.data(for: req, delegate: NoRedirect())
            let http = resp as? HTTPURLResponse
            let code = http?.statusCode ?? 0
            let ms = Int(Date().timeIntervalSince(start) * 1000)
            var detail = ""
            if (300..<400).contains(code), let loc = http?.value(forHTTPHeaderField: "Location") {
                detail = ", redirection vers " + (URL(string: loc)?.host ?? "?")
            } else if code == 200, let v = version(in: data) {
                detail = ", version \(v)"
            }
            line = "\(label) (\(net)) : HTTP \(code), \(ms) ms\(detail)"
        } catch {
            let ms = Int(Date().timeIntervalSince(start) * 1000)
            line = "\(label) (\(net)) : échec après \(ms) ms, \(error.localizedDescription)"
        }
        log.append(.app, line)
        return line
    }

    /// Noms des cookies que l'application a pour un hôte (jamais leurs valeurs).
    @discardableResult
    static func cookieNames(for url: URL, log: EventLog = EventLog()) -> [String] {
        let names = (HTTPCookieStorage.shared.cookies(for: url) ?? []).map(\.name).sorted()
        log.append(.app, "cookies de l'app pour \(url.host ?? "?") : "
                   + (names.isEmpty ? "aucun" : names.joined(separator: ", ")))
        return names
    }

    private static func version(in data: Data) -> String? {
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let v = obj["version"] as? String else { return nil }
        return String(v.prefix(7))
    }
}

/// Garde la réponse 30x pour voir où Access renvoie.
private final class NoRedirect: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest) async -> URLRequest? {
        nil
    }
}
