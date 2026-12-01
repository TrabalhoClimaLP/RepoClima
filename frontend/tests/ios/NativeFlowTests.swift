import XCTest

final class NativeFlowTests: XCTestCase {
    func testMobileSafariJourney() throws {
        continueAfterFailure = false
        let safari = XCUIApplication(bundleIdentifier: "com.apple.mobilesafari")
        safari.activate()
        let reload = safari.buttons["ReloadButton"]
        if reload.exists { reload.tap() }
        let web = safari.webViews.firstMatch
        let menu = safari.descendants(matching: .any).matching(NSPredicate(format: "label == 'Abrir menu'")).firstMatch
        XCTAssertTrue(menu.waitForExistence(timeout: 40), safari.debugDescription)
        screenshot("01-home")
        menu.tap()
        safari.buttons["Buscar destino"].tap()
        // The search requests location before any compass action.
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        for application in [safari, springboard, safari] {
            let permission = application.alerts.firstMatch
            if permission.waitForExistence(timeout: 2) {
                let allow = permission.buttons.matching(NSPredicate(format: "label BEGINSWITH[c] 'Allow' OR label BEGINSWITH[c] 'Permitir'")).firstMatch
                if allow.exists { allow.tap() }
            }
        }
        let field = web.textFields.firstMatch
        XCTAssertTrue(field.waitForExistence(timeout: 10), safari.debugDescription)
        field.tap()
        // Use a place name, since "Parque" also searches the parks category.
        field.typeText("Parque da Cidade")
        let option = web.descendants(matching: .any).matching(
            NSPredicate(format: "label CONTAINS[c] 'Parque' AND label CONTAINS[c] 'Brasília'")
        ).firstMatch
        XCTAssertTrue(option.waitForExistence(timeout: 15), safari.debugDescription)
        screenshot("02-keyboard-autocomplete")
        option.tap()
        let start = safari.buttons["Iniciar trajeto"]
        XCTAssertTrue(start.waitForExistence(timeout: 30), safari.debugDescription)
        safari.buttons["Recolher painel do destino"].tap()
        XCTAssertTrue(safari.buttons["Expandir painel do destino"].exists)
        screenshot("03-preview-collapsed")
        safari.buttons["Expandir painel do destino"].tap()
        start.tap()
        XCTAssertTrue(safari.buttons["Encerrar"].waitForExistence(timeout: 20), safari.debugDescription)
        let vehicle = safari.images["Seu veículo, visto em terceira pessoa"]
        waitForStableFrame(vehicle)
        // Native touches on the actual iOS Simulator, outside DevTools.
        let map = safari.otherElements["Mapa da navegação com radar de chuva"]
        let from = map.coordinate(withNormalizedOffset: CGVector(dx: 0.25, dy: 0.48))
        let to = map.coordinate(withNormalizedOffset: CGVector(dx: 0.65, dy: 0.48))
        from.press(forDuration: 0, thenDragTo: to, withVelocity: .slow, thenHoldForDuration: 0)
        let resume = safari.buttons["Voltar à navegação"]
        XCTAssertTrue(resume.waitForExistence(timeout: 10), safari.debugDescription)
        screenshot("04-manual-map")
        safari.buttons["Minha localização"].tap()
        XCTAssertTrue(resume.waitForNonExistence(timeout: 10))
        waitForStableFrame(vehicle)
        screenshot("05-recentered")
        safari.buttons["Encerrar"].tap()
        XCTAssertTrue(start.waitForExistence(timeout: 10), safari.debugDescription)
        let reopenedMenu = safari.descendants(matching: .any).matching(NSPredicate(format: "label == 'Abrir menu'")).firstMatch
        XCTAssertTrue(reopenedMenu.waitForExistence(timeout: 10), safari.debugDescription)
        XCTAssertLessThan(reopenedMenu.frame.midY, 200, reopenedMenu.debugDescription)
        reopenedMenu.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        XCTAssertTrue(safari.buttons["Limpar histórico"].waitForExistence(timeout: 10), safari.debugDescription)
        safari.buttons["Limpar histórico"].tap()
        safari.buttons["Restaurar filtros"].tap()
        screenshot("06-drawer")
        safari.buttons["Compromissos e alertas"].tap()
        let appointmentDestination = web.textFields.matching(
            NSPredicate(format: "placeholderValue == %@", "Buscar endereço ou local...")
        ).firstMatch
        XCTAssertTrue(appointmentDestination.waitForExistence(timeout: 10))
        appointmentDestination.tap()
        XCTAssertTrue((appointmentDestination.value as? String ?? "").contains("Parque"))
        screenshot("07-appointments-keyboard")
        safari.buttons["Voltar"].tap()
    }

    private func waitForStableFrame(_ element: XCUIElement) {
        var previous: CGRect?
        let stable = NSPredicate { _, _ in
            guard element.exists else { return false }
            let frame = element.frame
            defer { previous = frame }
            return frame.width > 0 && frame == previous
        }
        expectation(for: stable, evaluatedWith: element)
        waitForExpectations(timeout: 10)
    }

    private func screenshot(_ name: String) {
        let attachment = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
