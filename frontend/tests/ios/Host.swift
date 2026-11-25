import SwiftUI

// Xcode host for native UI tests. The tested application runs in Safari.
@main
struct RepoClimaQAHost: App {
    var body: some Scene {
        WindowGroup { Text("RepoClima — QA no Safari") }
    }
}
