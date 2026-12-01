import { readFileSync } from "node:fs";
import { expect, test } from "@playwright/test";
import journey from "./fixtures/journey.json" with { type: "json" };

// Deterministic provider fixtures are confined to tests. The app uses real APIs.
const destination = {
  name: "Parque da Cidade",
  address: "Parque da Cidade, Brasília, Distrito Federal",
  position: { lat: -15.8032, lon: -47.9084 },
};
test.beforeEach(async ({ page }) => {
  // Route geometry and gestures use the real map renderer with a local style.
  const style = {
    version: 8,
    sources: {},
    layers: [
      {
        id: "background",
        type: "background",
        paint: { "background-color": "#182229" },
      },
    ],
  };
  await page.route("https://api.mapbox.com/styles/v1/mapbox/dark-v11**", (r) =>
    r.fulfill({ json: style }),
  );
  await page.route("https://tiles.openfreemap.org/styles/liberty", (r) =>
    r.fulfill({ json: style }),
  );
  await page.route("**/api/traffic/status", (r) =>
    r.fulfill({
      json: {
        configured: false,
        provider: "TomTom",
        tiles: "/api/traffic/tiles/{z}/{x}/{y}.png",
        attribution: "© TomTom",
      },
    }),
  );
  await page.route("**/api/appointments", (r) =>
    r.fulfill({ json: { appointments: [] } }),
  );
  await page.route("**/api/notifications", (r) =>
    r.fulfill({ json: { notifications: [] } }),
  );
  await page.route("**/api/weather?**", (r) =>
    r.fulfill({
      json: { ...journey.weather[0].weather, at: new Date().toISOString() },
    }),
  );
  await page.route("**/api/places**", (r) =>
    r.fulfill({ json: [destination] }),
  );
  await page.route("**/api/route-weather", (r) =>
    r.fulfill({
      json: {
        ...journey,
        weather: journey.weather.map((s) => ({
          ...s,
          weather: s.weather
            ? { ...s.weather, at: new Date().toISOString() }
            : null,
        })),
      },
    }),
  );
  await page.route("**/api/radar", (r) =>
    r.fulfill({
      json: {
        host: "https://tilecache.rainviewer.com",
        generated: Math.floor(Date.now() / 1000),
        radar: {
          past: [
            {
              time: Math.floor(Date.now() / 1000) - 600,
              path: "/v2/radar/test-past",
            },
            {
              time: Math.floor(Date.now() / 1000),
              path: "/v2/radar/test-current",
            },
          ],
        },
      },
    }),
  );
  await page.route("https://tilecache.rainviewer.com/v2/radar/test-*/**", (r) =>
    r.fulfill({
      contentType: "image/png",
      headers: { "Access-Control-Allow-Origin": "*" },
      body: readFileSync(new URL("./fixtures/radar.png", import.meta.url)),
    }),
  );
});

test("destination → GPS → weather preview → navigation → stop", async ({
  page,
  context,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page
    .getByLabel("Destino", { exact: true })
    .fill("Parque da Cidade, Brasília");
  await page.getByRole("button", { name: "Buscar destino" }).click();
  await page
    .getByRole("option", { name: /Parque da Cidade Parque da Cidade/ })
    .click();
  await expect(
    page.getByRole("heading", { name: "Parque da Cidade" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Iniciar trajeto" }),
  ).toBeEnabled({ timeout: 20_000 });
  await page
    .getByRole("button", { name: "Salvar destino", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Remover destino dos salvos" }),
  ).toBeVisible();
  await page.screenshot({ path: "test-results/preview-mobile.png" });
  await page.getByRole("button", { name: "Iniciar trajeto" }).click();
  await expect(page.getByRole("button", { name: "Encerrar" })).toBeVisible();
  await expect(page.locator(".navigation-map")).toHaveAttribute(
    "data-view",
    "third-person",
  );
  await expect(
    page.getByLabel("Seu veículo, visto em terceira pessoa"),
  ).toBeVisible();
  await expect(page.locator(".rain-atmosphere")).toHaveCount(0);
  await expect(
    page.locator(".rain-location-marker:visible").first(),
  ).toBeVisible();
  // The car must sit above the dashboard, low in the usable map, after easing.
  await expect
  .poll(
    async () => {
      const vehicle = await page.locator(".vehicle-marker").boundingBox();
      const sheet = await page.locator(".driving-sheet").boundingBox();
      if (!vehicle || !sheet) return false;
      const center = vehicle.y + vehicle.height / 2;
      return center < sheet.y - 30 && center > 145 + (sheet.y - 145) * 0.6;
    },
    { timeout: 15_000 },
  )
  .toBe(true);
  await expect(page.getByText("GPS ativo", { exact: true })).toBeVisible();
  const midpoint = journey.route.geometry.coordinates[40];
  await context.setGeolocation({
    longitude: midpoint[0],
    latitude: midpoint[1],
    accuracy: 5,
  });
  await expect(page.locator(".turn-card")).toBeVisible();
  await page.getByRole("button", { name: "Ver rota inteira" }).click();
  await expect(page.locator(".navigation-map")).toHaveAttribute(
    "data-view",
    "overview",
  );
  await page.getByRole("button", { name: "Voltar à navegação" }).click();
  await expect(page.locator(".navigation-map")).toHaveAttribute(
    "data-view",
    "third-person",
  );
  await expect
    .poll(async () => {
      const car = await page.locator(".vehicle-marker").boundingBox();
      const panel = await page.locator(".driving-sheet").boundingBox();
      return (
        !!car &&
        !!panel &&
        car.y + car.height / 2 > 145 + (panel.y - 145) * 0.6 &&
        car.y + car.height / 2 < panel.y - 30
      );
    })
    .toBe(true);
  await page.screenshot({ path: "test-results/driving-mobile.png" });
  await page.getByRole("button", { name: "Encerrar" }).click();
  await expect(
    page.getByRole("button", { name: "Iniciar trajeto" }),
  ).toBeVisible();
  await expect(page.locator(".vehicle-marker")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("GPS denial keeps the user out of driving mode and offers retry", async ({
  page,
}) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "geolocation", {
      value: {
        getCurrentPosition: (
          _success: unknown,
          error: (e: { code: number; message: string }) => void,
        ) => error({ code: 1, message: "denied" }),
      },
    });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Ativar GPS" }).click();
  await expect(page.getByRole("alert")).toContainText("Permita a localização");
  await expect(page.getByRole("button", { name: "Encerrar" })).toHaveCount(0);
});

test("appointment inputs keep the iOS minimum font size", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Compromissos e alertas" }).click();
  const dialog = page.getByRole("dialog");
  const inputs = dialog.locator("input:not([type=checkbox])");
  await expect(inputs).toHaveCount(3);
  for (const input of await inputs.all()) {
    await expect(input).toHaveCSS("font-size", "16px");
  }
  await dialog.getByPlaceholder("Buscar endereço ou local...").fill("Parque");
  await dialog.getByRole("button", { name: /Parque da Cidade/ }).click();
  await expect(
    dialog.getByText("Destino selecionado: Parque da Cidade"),
  ).toBeVisible();
});

test("radar controls select a timestamp, opacity and visibility", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Radar", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(
    dialog.getByRole("heading", { name: "O tempo no caminho" }),
  ).toBeVisible();
  await dialog.getByLabel("Mostrar chuva no mapa").uncheck();
  await expect(dialog.getByLabel("Mostrar chuva no mapa")).not.toBeChecked();
  await dialog.getByLabel("Mostrar chuva no mapa").check();
  await dialog.locator("#radar-opacity").fill("0.35");
  await expect(dialog.getByText("35%")).toBeVisible();
  await dialog.locator("#radar-time").fill("0");
  await expect(dialog.locator("#radar-time")).toHaveValue("0");
  await expect(dialog).toContainText(
    "Sem manchas no mapa não garante ausência de chuva",
  );
});

test("saved places have a useful empty state and can start a destination search", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Salvos", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Seus favoritos moram aqui." }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Buscar um destino" }).click();
  await expect(page.getByLabel("Destino", { exact: true })).toBeVisible();
});

test("dry weather does not produce rain particles", async ({ page }) => {
  await page.route("**/api/weather?**", (r) =>
    r.fulfill({
      json: {
        ...journey.weather[0].weather,
        code: 0,
        condition: "Céu limpo",
        precipitation_mm: 0,
        raining: false,
        at: new Date().toISOString(),
      },
    }),
  );
  await page.goto("/");
  await expect(page.locator(".top-weather")).toContainText("Céu limpo");
  await expect(page.locator(".rain-atmosphere")).toHaveAttribute(
    "data-active",
    "false",
  );
});

test("off-road GPS uses a road entrance without repeated route requests", async ({
  page,
  context,
}) => {
  const requested = { lat: -15.7889, lon: -47.8828 };
  await context.setGeolocation({
    latitude: requested.lat,
    longitude: requested.lon,
    accuracy: 5,
  });
  let plans = 0;
  await page.route("**/api/route-weather", (r) => {
    plans++;
    return r.fulfill({
      json: {
        ...journey,
        route: {
          ...journey.route,
          origin_access: {
            requested,
            road_position: {
              lat: journey.route.geometry.coordinates[0][1],
              lon: journey.route.geometry.coordinates[0][0],
            },
            distance_m: 580,
            name: "Via próxima",
          },
        },
        weather: journey.weather.map((s) => ({
          ...s,
          weather: s.weather
            ? { ...s.weather, at: new Date().toISOString() }
            : null,
        })),
      },
    });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("Parque da Cidade");
  await page.getByRole("button", { name: "Buscar destino" }).click();
  await page
    .getByRole("option", { name: /Parque da Cidade Parque da Cidade/ })
    .click();
  await expect(page.locator(".road-access-note")).toContainText(
    "via mais próxima",
  );
  await expect(
    page.getByRole("button", { name: "Iniciar trajeto" }),
  ).toBeEnabled({ timeout: 20_000 });
  await page.getByRole("button", { name: "Iniciar trajeto" }).click();
  await expect(
    page.getByRole("heading", { name: "Siga até a via mais próxima" }),
  ).toBeVisible();
  await context.setGeolocation({
    latitude: requested.lat + 0.0001,
    longitude: requested.lon,
    accuracy: 5,
  });
  await expect(page.locator(".turn-card")).toContainText("Via próxima");
  await context.setGeolocation({
    latitude: requested.lat + 0.0002,
    longitude: requested.lon,
    accuracy: 5,
  });
  // Allow both GPS fixes through the watch callback; no recalc loop should start.
  await page.waitForTimeout(1100);
  expect(plans).toBe(1);
  await expect(page.locator(".vehicle-marker")).toHaveCSS("width", "38px");
  await page.getByRole("button", { name: "Encerrar" }).click();
});

test("desktop shows only the full-window application", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/");
  await expect(
    page.getByRole("button", { name: "Para onde vamos?" }),
  ).toBeVisible();
  expect(await page.locator(".app").boundingBox()).toMatchObject({
    x: 0,
    y: 0,
    width: 1440,
    height: 900,
  });
  await expect(page.locator(".desktop-intro, .desktop-note")).toHaveCount(0);
});

test("traffic layer and current speeds can be shown and hidden", async ({
  page,
}) => {
  const now = new Date().toISOString();
  const traffic = {
    provider: "TomTom",
    status: "available",
    fetched_at: now,
    samples: [
      {
        position: { lat: -15.79, lon: -47.88 },
        distance_m: 1000,
        flow: {
          current_speed_kmh: 15,
          free_flow_speed_kmh: 60,
          current_travel_time_s: 120,
          free_flow_travel_time_s: 30,
          confidence: 0.9,
          road_closure: false,
          severity: "heavy",
          queried_at: now,
          geometry: {
            type: "LineString",
            coordinates: [
              [-47.88, -15.79],
              [-47.881, -15.791],
            ],
          },
        },
      },
    ],
  };
  await page.route("**/api/traffic/status", (r) =>
    r.fulfill({
      json: {
        configured: true,
        provider: "TomTom",
        tiles: "/api/traffic/tiles/{z}/{x}/{y}.png",
        attribution: "© TomTom",
      },
    }),
  );
  await page.route("**/api/traffic/tiles/**", (r) =>
    r.fulfill({
      contentType: "image/png",
      headers: { "Access-Control-Allow-Origin": "*" },
      body: readFileSync(new URL("./fixtures/radar.png", import.meta.url)),
    }),
  );
  await page.route("**/api/route-weather", (r) =>
    r.fulfill({
      json: {
        ...journey,
        traffic,
        weather: journey.weather.map((s) => ({
          ...s,
          weather: s.weather ? { ...s.weather, at: now } : null,
        })),
      },
    }),
  );
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("Parque da Cidade");
  await page.getByRole("button", { name: "Buscar destino" }).click();
  await page
    .getByRole("option", { name: /Parque da Cidade Parque da Cidade/ })
    .click();
  await expect(page.locator(".route-traffic-note")).toContainText(
    "Trânsito intenso",
  );
  await page
    .getByRole("button", { name: "Trânsito ao vivo", exact: true })
    .click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText("TomTom Traffic")).toBeVisible();
  await expect(dialog.locator(".traffic-speed")).toContainText("15");
  await dialog.getByLabel("Mostrar trânsito no mapa").uncheck();
  await expect(dialog.getByLabel("Mostrar trânsito no mapa")).not.toBeChecked();
  await dialog.getByLabel("Mostrar trânsito no mapa").check();
  await expect(dialog).toContainText("estimativa OSRM");
});

test("rain only animates inside the visible radar patch and follows panning", async ({
  page,
}) => {
  await page.route("https://tilecache.rainviewer.com/v2/radar/test-*/**", (r) =>
    r.fulfill({
      contentType: "image/png",
      headers: { "Access-Control-Allow-Origin": "*" },
      body: readFileSync(
        new URL(
          r.request().url().includes("test-current")
            ? "./fixtures/radar-patch.png"
            : "./fixtures/radar.png",
          import.meta.url,
        ),
      ),
    }),
  );
  await page.goto("/");
  const rain = page.locator(".rain-atmosphere");
  await expect(rain).toHaveAttribute("data-active", "true", { timeout: 20000 });
  const westPixels = await rain.evaluate((canvas) => {
    const node = canvas as HTMLCanvasElement,
      ctx = node.getContext("2d")!;
    const data = ctx.getImageData(
      0,
      0,
      Math.floor(node.width * 0.4),
      node.height,
    ).data;
    return data.some((value, index) => index % 4 === 3 && value > 0);
  });
  expect(westPixels).toBe(false);
  await page.mouse.move(160, 330);
  await page.mouse.down();
  await page.mouse.move(365, 330, { steps: 8 });
  await page.mouse.up();
  await expect(rain).toHaveAttribute("data-active", "false");
  await page.getByRole("button", { name: "Radar", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.locator("#radar-time").fill("0");
  await expect(rain).toHaveAttribute("data-active", "false");
});

test("route weather refresh replaces every point without recalculating the route", async ({
  page,
}) => {
  const now = new Date().toISOString();
  let updates = 0;
  const points = Array.from({ length: 11 }, (_, i) => ({
    position: {
      lat: journey.route.geometry.coordinates[
        Math.round((i * (journey.route.geometry.coordinates.length - 1)) / 10)
      ][1],
      lon: journey.route.geometry.coordinates[
        Math.round((i * (journey.route.geometry.coordinates.length - 1)) / 10)
      ][0],
    },
    distance_m: i * 1000,
    weather: { ...journey.weather[0].weather!, at: now },
  }));
  await page.route("**/api/route-weather", (r) =>
    r.fulfill({
      json: {
        ...journey,
        route: { ...journey.route, distance_m: 10000 },
        weather: points,
      },
    }),
  );
  await page.route("**/api/weather/route", (r) => {
    updates++;
    return r.fulfill({
      json: {
        weather: points.map((p) => ({
          ...p,
          weather: {
            ...p.weather,
            code: 0,
            condition: "Céu limpo",
            temperature_c: 30,
            precipitation_mm: 0,
            raining: false,
          },
        })),
        partial: false,
        fetched_at: now,
      },
    });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("Parque");
  await page.getByRole("button", { name: "Buscar destino" }).click();
  await page
    .getByRole("option", { name: /Parque da Cidade Parque da Cidade/ })
    .click();
  await expect(page.locator(".route-weather-update")).toContainText(
    "11 pontos",
  );
  await expect(page.locator(".route-weather-marker")).toHaveCount(11);
  await page
    .getByRole("button", { name: "Atualizar clima do trajeto" })
    .click();
  await expect(page.locator(".weather-timeline")).toContainText("30°");
  await expect(page.locator(".route-weather-marker")).toHaveCount(11);
  await expect(page.locator(".rain-location-marker")).toHaveCount(0);
  expect(updates).toBe(1);
});

test("autocomplete debounces typing and immediate submit cancels its pending timer", async ({
  page,
}) => {
  const queries: string[] = [];
  const endpoints: string[] = [];
  await page.route("**/api/places**", (r) => {
    const url = new URL(r.request().url());
    queries.push(url.searchParams.get("q")!);
    endpoints.push(url.pathname);
    // Only the magnifier search (DF + viability) knows travel time and opening hours.
    return r.fulfill({
      json:
        url.pathname === "/api/places"
          ? [{ ...destination, duration_s: 540, status: "ABERTO_24H" }]
          : [destination],
    });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  // The fake clock keeps flowing unless paused; on a busy machine the debounce
  // would fire between typing and clicking the magnifier.
  await page.clock.install();
  await page.clock.pauseAt(Date.now() + 1_000);
  const input = page.getByRole("combobox", { name: "Destino", exact: true });
  await expect(
    page.getByText("Sugestões perto de você", { exact: true }),
  ).toBeVisible();
  await input.fill("Pa");
  await page.clock.runFor(600);
  expect(queries).toEqual([]);
  await input.fill("Par");
  await page.clock.runFor(200);
  await input.fill("Parque");
  await page.clock.runFor(300);
  expect(queries).toEqual([]);
  await page.clock.runFor(200);
  await expect(page.getByRole("option")).toHaveCount(1);
  expect(queries).toEqual(["Parque"]);
  await input.fill("Parque da Cidade");
  await page
    .getByRole("button", { name: "Buscar destino", exact: true })
    .click();
  await expect.poll(() => queries.length).toBe(2);
  await page.clock.runFor(600);
  expect(queries).toEqual(["Parque", "Parque da Cidade"]);
  expect(endpoints).toEqual(["/api/places/suggest", "/api/places"]);
  await expect(page.getByRole("option")).toContainText("9 min de carro");
  await expect(page.getByRole("option")).toContainText("Aberto 24 horas");
  await input.press("ArrowDown");
  await expect(page.getByRole("option")).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await input.press("Enter");
  await expect(
    page.getByRole("heading", { name: destination.name }),
  ).toBeVisible();
});

test("editing a query cancels old results and clearing it hides suggestions", async ({
  page,
}) => {
  let release: () => void = () => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/places**", async (r) => {
    const old = new URL(r.request().url()).searchParams.get("q") === "Antigo";
    if (old) await gate;
    await r
      .fulfill({
        json: [
          { ...destination, name: old ? "Resultado antigo" : "Resultado novo" },
        ],
      })
      .catch(() => {});
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  const input = page.getByLabel("Destino", { exact: true });
  const oldRequest = page.waitForRequest((r) => r.url().includes("q=Antigo"));
  await input.fill("Antigo");
  await oldRequest;
  await input.fill("Novo");
  await expect(
    page.getByRole("option", { name: /Resultado novo/ }),
  ).toBeVisible();
  release();
  await expect(page.getByRole("option")).toHaveCount(1);
  await expect(
    page.getByRole("option", { name: /Resultado antigo/ }),
  ).toHaveCount(0);
  await input.fill("");
  await expect(page.getByRole("option")).toHaveCount(0);
  await expect(page.getByText("Encontrando seu próximo destino…")).toHaveCount(
    0,
  );
});

test("drawer clears only history and restores persisted layer preferences", async ({
  page,
}) => {
  await page.addInitScript((place) => {
    if (localStorage.getItem("paondi_state_v1") !== null) return;
    localStorage.setItem(
      "paondi_state_v1",
      JSON.stringify({
        version: 1,
        saved: [place],
        recent: [place],
        filters: {
          radarVisible: false,
          radarOpacity: 0.35,
          trafficVisible: false,
        },
        map: { lat: -15.79, lon: -47.88, zoom: 14, pitch: 20, bearing: 90 },
      }),
    );
  }, destination);
  await page.goto("/");
  await page.getByRole("button", { name: "Abrir menu" }).click();
  const menu = page.getByRole("dialog", { name: "Menu do Paondi?" });
  await expect(menu).toBeVisible();
  await menu.getByRole("button", { name: "Limpar histórico" }).click();
  await expect(
    menu.getByRole("button", { name: "Limpar histórico" }),
  ).toBeDisabled();
  await menu.getByRole("button", { name: "Restaurar filtros" }).click();
  await menu.getByRole("button", { name: "Voltar" }).click();
  await page.reload();
  const state = await page.evaluate(() =>
    JSON.parse(localStorage.getItem("paondi_state_v1")!),
  );
  expect(state.saved).toEqual([destination]);
  expect(state.recent).toEqual([]);
  expect(state.filters).toEqual({
    radarVisible: true,
    radarOpacity: 0.64,
    trafficVisible: true,
    avoidRain: false,
  });
  expect(state.map.bearing).toBeCloseTo(90);
  expect(state.map.pitch).toBeCloseTo(20);
  await page.getByRole("button", { name: "Abrir menu" }).click();
  await page
    .getByRole("button", { name: "Buscar destino", exact: true })
    .click();
  const input = page.getByLabel("Destino", { exact: true });
  await expect(input).toBeFocused();
  const dialogBounds = await page.getByRole("dialog").boundingBox();
  expect(dialogBounds?.width).toBe(page.viewportSize()!.width);
  expect(
    await input.evaluate((el) => parseFloat(getComputedStyle(el).fontSize)),
  ).toBeGreaterThanOrEqual(16);
});

test("home and destination sheets collapse without hiding their primary actions", async ({
  page,
}) => {
  await page.setViewportSize({ width: 402, height: 714 });
  await page.goto("/");
  await page.getByRole("button", { name: "Recolher painel inicial" }).click();
  await expect(
    page.getByRole("button", { name: "Meus lugares", exact: true }),
  ).toBeHidden();
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("Parque");
  await page.getByRole("option").click();
  await expect(
    page.getByRole("button", { name: "Iniciar trajeto" }),
  ).toBeEnabled();
  // In short Safari viewports map controls must not cover the menu trigger.
  await page.getByRole("button", { name: "Abrir menu" }).click();
  await expect(
    page.getByRole("dialog", { name: "Menu do Paondi?" }),
  ).toBeVisible();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Voltar" })
    .click();
  await page
    .getByRole("button", { name: "Recolher painel do destino" })
    .click();
  await expect(page.locator(".weather-timeline")).toBeHidden();
  await expect(
    page.getByRole("heading", { name: destination.name }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Iniciar trajeto" }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Expandir painel do destino" })
    .click();
  await expect(page.locator(".weather-timeline")).toBeVisible();
});

test("manual rotation pauses GPS following and the location button resumes it", async ({
  page,
  context,
}) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("Parque");
  await page.getByRole("option").click();
  await page.getByRole("button", { name: "Iniciar trajeto" }).click();
  const map = page.locator(".navigation-map");
  await expect(map).toHaveAttribute("data-view", "third-person");
  // Wait for the initial camera before starting a manual gesture.
  await expect
    .poll(async () =>
      page.evaluate(
        () => JSON.parse(localStorage.getItem("paondi_state_v1")!).map.pitch,
      ),
    )
    .toBeCloseTo(57);
  const initialBearing = await page.evaluate(
    () => JSON.parse(localStorage.getItem("paondi_state_v1")!).map.bearing,
  );
  await page.mouse.move(180, 300);
  await page.mouse.down({ button: "right" });
  await page.mouse.move(290, 345, { steps: 12 });
  await page.mouse.up({ button: "right" });
  await expect(map).toHaveAttribute("data-view", "overview");
  await expect
    .poll(async () =>
      page.evaluate(
        () => JSON.parse(localStorage.getItem("paondi_state_v1")!).map.bearing,
      ),
    )
    .not.toBeCloseTo(initialBearing);
  const midpoint = journey.route.geometry.coordinates[20];
  await context.setGeolocation({
    latitude: midpoint[1],
    longitude: midpoint[0],
    accuracy: 5,
  });
  await expect(map).toHaveAttribute("data-view", "overview");
  await page.getByRole("button", { name: "Minha localização" }).click();
  await expect(map).toHaveAttribute("data-view", "third-person");
  const state = await page.evaluate(() =>
    JSON.parse(localStorage.getItem("paondi_state_v1")!),
  );
  expect(state.filters.radarVisible).toBe(true);
});

test("suggestions use GPS automatically before touching the compass and rank nearby places first", async ({
  page,
  context,
}) => {
  const position = { latitude: -15.836, longitude: -48.042, accuracy: 10 };
  await context.setGeolocation(position);
  let query: URL | undefined;
  await page.route("**/api/places**", (r) => {
    query = new URL(r.request().url());
    return r.fulfill({
      json: [
        {
          ...destination,
          name: "Mercado distante",
          position: { lat: -15.7, lon: -47.7 },
        },
        {
          ...destination,
          name: "Mercado próximo",
          position: { lat: -15.835, lon: -48.042 },
        },
      ],
    });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await expect(
    page.getByText("Sugestões perto de você", { exact: true }),
  ).toBeVisible();
  await page.getByLabel("Destino", { exact: true }).fill("Mercado");
  await expect(page.getByRole("option")).toHaveCount(2);
  expect(Number(query!.searchParams.get("lat"))).toBeCloseTo(position.latitude);
  expect(Number(query!.searchParams.get("lon"))).toBeCloseTo(
    position.longitude,
  );
  await expect(page.getByRole("option").first()).toContainText(
    "Mercado próximo",
  );
  await expect(page.getByRole("option").first()).toContainText("de você");
});

test("search remains usable around the visible map when location is denied", async ({
  page,
}) => {
  await page.addInitScript(() => {
    localStorage.setItem(
      "paondi_state_v1",
      JSON.stringify({
        version: 1,
        map: { lat: -15.88, lon: -48.01, zoom: 13, bearing: 0, pitch: 0 },
      }),
    );
    Object.defineProperty(navigator, "geolocation", {
      value: {
        getCurrentPosition: (
          _success: unknown,
          error: (value: { code: number }) => void,
        ) => error({ code: 1 }),
      },
    });
  });
  let query: URL | undefined;
  await page.route("**/api/places**", (r) => {
    query = new URL(r.request().url());
    return r.fulfill({ json: [destination] });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await expect(
    page.getByText("Sugestões perto da área visível do mapa"),
  ).toBeVisible();
  await page.getByLabel("Destino", { exact: true }).fill("Parque");
  await expect(page.getByRole("option")).toHaveCount(1);
  expect(Number(query!.searchParams.get("lat"))).toBeCloseTo(-15.88);
  expect(Number(query!.searchParams.get("lon"))).toBeCloseTo(-48.01);
  await expect(page.getByRole("option")).toContainText("do centro do mapa");
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("search results can be shown as pins on the map and a pin chooses the destination", async ({
  page,
}) => {
  const markets = [
    {
      name: "Mercado Norte",
      address: "SQN 111",
      position: { lat: -15.7486, lon: -47.9 },
    },
    {
      name: "Oba Hortifruti",
      address: "CLN 110",
      position: { lat: -15.765, lon: -47.875 },
    },
    {
      name: "Pão de Açúcar",
      address: "CLN 210",
      position: { lat: -15.735, lon: -47.86 },
      duration_s: 600,
      status: "FECHADO",
    },
  ];
  const maxes: (string | null)[] = [];
  await page.route("**/api/places**", (r) => {
    maxes.push(new URL(r.request().url()).searchParams.get("max"));
    return r.fulfill({ json: markets });
  });
  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("mercado");
  await expect(page.getByRole("option")).toHaveCount(3);
  await page.getByRole("button", { name: "Ver no mapa" }).click();
  await expect(
    page
      .getByRole("status")
      .filter({ hasText: "Exibindo 3 resultados para “mercado”." }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Limpar resultados da tela" }),
  ).toBeVisible();
  await expect(page.locator(".place-pin")).toHaveCount(3);
  // A place closed on arrival keeps its white dot, dimmed and labelled.
  const closed = page.getByRole("button", {
    name: /Ir para Pão de Açúcar/,
  });
  await expect(closed).toContainText("Pão de Açúcar");
  await expect(closed).toContainText("Fechado");
  await expect(closed).toHaveClass(/is-closed/);
  // The list asked for the default few; the map asked for many more pins.
  expect(maxes).toEqual([null, "30"]);
  await expect(
    page.getByRole("button", { name: "Ir para Oba Hortifruti" }),
  ).toContainText("Oba Hortifruti");
  await page.getByRole("button", { name: "Ir para Oba Hortifruti" }).click();
  await expect(
    page.getByRole("heading", { name: "Oba Hortifruti" }),
  ).toBeVisible();
  await expect(page.locator(".place-pin")).toHaveCount(0);
});

test("updates place status when arrival time crosses opening or closing hours", async ({
  page,
}) => {
  await page.clock.install();
  // 21:45 (15 min antes de fechar às 22:00)
  await page.clock.setFixedTime(new Date("2026-12-01T21:45:00-03:00"));

  await page.route("**/api/places**", async (r) => {
  const nowMs = await page.evaluate(() => Date.now());
  const arrival = new Date(nowMs + 20 * 60 * 1000); // +20 min de carro
  const hour = arrival.getHours();

  // Aberto entre 08:00 e 22:00 no horário de chegada
  const isOpenOnArrival = hour >= 8 && hour < 22;

    return r.fulfill({
      json: [
        {
          name: "Farmácia Central",
          address: "CLN 111",
          position: { lat: -15.75, lon: -47.89 },
          duration_s: 1200, // 20 minutos de trajeto
          status: isOpenOnArrival ? "VIÁVEL" : "FECHADO",
        },
      ],
    });
  });

  await page.goto("/");
  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  const input = page.getByLabel("Destino", { exact: true });

  // 1) Busca às 21:45 com 20 min de trajeto -> chegada 22:05 -> Fechado na chegada
  await input.fill("Farmácia");
  await expect(page.getByRole("option")).toContainText("Fechado na chegada");

  // 2) Avança o relógio para 07:45 do dia seguinte -> chegada 08:05 -> Aberto na chegada
  await page.clock.setFixedTime(new Date("2026-12-02T07:45:00-03:00"));
  await input.fill("Farmácia Central");
  await expect(page.getByRole("option")).toContainText("Aberto na chegada");

  // 3) Seleciona o destino e valida o aviso na prévia se escolher um local fechado
  await page.getByRole("option").click();
  await expect(
    page.getByRole("heading", { name: "Farmácia Central" }),
  ).toBeVisible();
});

test("demonstration mode is hidden by default and simulates closed places and rain", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Abrir menu" }).click();
  const menu = page.getByRole("dialog");
  await expect(
    menu.getByRole("button", { name: "Trânsito ao vivo" }),
  ).toBeVisible();
  await expect(
    menu.getByRole("button", { name: "Modo demonstração" }),
  ).toHaveCount(0);

  await page.goto("/?demo=1");
  await page.getByRole("button", { name: "Abrir menu" }).click();
  await page.getByRole("button", { name: "Modo demonstração" }).click();
  const panel = page.getByRole("dialog", { name: "Modo demonstração" });
  await panel.getByRole("button", { name: "Fechados na chegada" }).click();
  await panel.getByRole("button", { name: "Chuva em toda a rota" }).click();
  await expect(
    panel.getByRole("button", { name: "Fechados na chegada" }),
  ).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press("Escape");
  await expect(
    page.getByRole("button", { name: "Demonstração" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("Parque");
  await expect(page.getByRole("option")).toHaveCount(1);
  await expect(page.getByRole("option")).toContainText("Fechado");
});

test("demonstration presets simulate a storm on the route and drive through it", async ({
  page,
}) => {
  await page.goto("/?demo=1");
  await page.getByRole("button", { name: "Abrir menu" }).click();
  await page.getByRole("button", { name: "Modo demonstração" }).click();
  const panel = page.getByRole("dialog", { name: "Modo demonstração" });
  await panel.getByRole("button", { name: "Tempestade no caminho" }).click();
  await expect(
    panel.getByRole("button", { name: "Tempestade no meio da rota" }),
  ).toHaveAttribute("aria-pressed", "true");
  await panel.getByRole("button", { name: "Simular trajeto" }).click();
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "Para onde vamos?" }).click();
  await page.getByLabel("Destino", { exact: true }).fill("Parque da Cidade");
  await page.getByRole("button", { name: "Buscar destino" }).click();
  await page.getByRole("option").first().click();
  await expect(page.getByText("Chuva em trechos do caminho")).toBeVisible({
    timeout: 20_000,
  });
  await page.getByRole("button", { name: "Iniciar trajeto" }).click();
  await expect(page.getByText("Tempestade no caminho")).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Demonstração" }),
  ).toBeVisible();
});
