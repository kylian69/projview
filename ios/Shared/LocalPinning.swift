import CryptoKit
import Foundation
import Security

/// Épinglage de la clé publique du serveur local (D46) : le certificat est
/// auto-signé et refait à chaque démarrage, mais la clé reste la même.
enum LocalPinning {
    /// SHA-256, en base64, de la clé au format DER SubjectPublicKeyInfo.
    /// `SecKeyCopyExternalRepresentation` rend le point X9.63 brut :
    /// CryptoKit le convertit au format attendu.
    static func spkiHash(x963 data: Data) -> String? {
        guard let key = try? P256.Signing.PublicKey(x963Representation: data) else { return nil }
        return Data(SHA256.hash(data: key.derRepresentation)).base64EncodedString()
    }

    /// Empreinte de la clé du certificat feuille, ou nil (clé autre que P-256).
    static func spkiHash(of trust: SecTrust) -> String? {
        guard let key = SecTrustCopyKey(trust),
              let raw = SecKeyCopyExternalRepresentation(key, nil) as Data? else { return nil }
        return spkiHash(x963: raw)
    }

    enum Decision: Equatable {
        /// Pas l'adresse locale : vérification normale d'iOS (tunnel).
        case systemDefault
        /// Clé reconnue : le certificat auto-signé est accepté.
        case accept
        /// Clé inconnue : connexion annulée avant l'envoi de la requête.
        case reject
    }

    static func decide(host: String, port: Int, hash: String?,
                       endpoint: (host: String, port: Int)? = Connection.pinnedEndpoint,
                       pin: String = Connection.localPin) -> Decision {
        guard let endpoint, host == endpoint.host, port == endpoint.port else { return .systemDefault }
        return hash == pin ? .accept : .reject
    }
}

/// Délégué des requêtes du résumé : ne suit aucune redirection, et vérifie la
/// clé du serveur local. Le TLS se négocie avant l'envoi de la requête : une
/// clé refusée n'a donc jamais reçu le jeton.
final class SummarySessionDelegate: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    private let lock = NSLock()
    private var refused = false
    private let endpoint: (host: String, port: Int)?
    private let pin: String

    init(endpoint: (host: String, port: Int)? = Connection.pinnedEndpoint, pin: String = Connection.localPin) {
        self.endpoint = endpoint
        self.pin = pin
    }
    var rejectedLocalServer: Bool { lock.withLock { refused } }

    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }

    func urlSession(_ session: URLSession, task: URLSessionTask,
                    didReceive challenge: URLAuthenticationChallenge,
                    completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void) {
        let space = challenge.protectionSpace
        guard space.authenticationMethod == NSURLAuthenticationMethodServerTrust,
              let trust = space.serverTrust else {
            completionHandler(.performDefaultHandling, nil)
            return
        }
        switch LocalPinning.decide(host: space.host, port: space.port, hash: LocalPinning.spkiHash(of: trust),
                                   endpoint: endpoint, pin: pin) {
        case .systemDefault:
            completionHandler(.performDefaultHandling, nil)
        case .accept:
            completionHandler(.useCredential, URLCredential(trust: trust))
        case .reject:
            lock.withLock { refused = true }
            completionHandler(.cancelAuthenticationChallenge, nil)
        }
    }
}
