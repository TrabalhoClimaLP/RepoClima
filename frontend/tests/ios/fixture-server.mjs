// Test-only providers for native Safari, which cannot use Playwright routing.
import { createServer } from "node:http";
import { readFileSync } from "node:fs";
const fixture = JSON.parse(readFileSync(new URL("../fixtures/journey.json", import.meta.url)));
const place = { name: "Parque da Cidade", address: "Parque da Cidade, Brasília, Distrito Federal", position: { lat: -15.8032, lon: -47.9084 } };
createServer((req, res) => {
  res.setHeader("Access-Control-Allow-Origin", "*");
  const url = new URL(req.url, "http://127.0.0.1:8080");
  const at = new Date().toISOString();
  const weather = { ...fixture.weather[0].weather, code: 0, condition: "Céu limpo", precipitation_mm: 0, at };
  if (url.pathname.endsWith(".png")) {
    res.setHeader("Content-Type", "image/png");
    res.end(readFileSync(new URL("../fixtures/radar.png", import.meta.url)));
    return;
  }
  const payload = {
    "/api/weather": weather,
    "/api/appointments": { appointments: [] },
    "/api/notifications": { notifications: [] },
    "/api/places": [place],
    "/api/places/suggest": [place],
    "/api/route-weather": { ...fixture, weather: fixture.weather.map(s => ({ ...s, weather })), generated_at: at },
    "/api/weather/route": { weather: fixture.weather.map(s => ({ ...s, weather })), partial: false, generated_at: at },
    "/api/traffic/status": { configured: false, provider: "TomTom", tiles: "/api/traffic/tiles/{z}/{x}/{y}.png", attribution: "© TomTom" },
    "/api/radar": { host: "http://127.0.0.1:8080", generated: Math.floor(Date.now() / 1000), radar: { past: [{ time: Math.floor(Date.now() / 1000), path: "/v2/radar/native" }] } },
  }[url.pathname];
  res.statusCode = payload ? 200 : 404;
  res.setHeader("Content-Type", "application/json");
  res.end(JSON.stringify(payload ?? { error: { message: "Fixture not found" } }));
}).listen(8080, "127.0.0.1", () => console.log("Native QA fixtures: http://127.0.0.1:8080"));
