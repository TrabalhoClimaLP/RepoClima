import { afterEach, expect, it, vi } from "vitest";
import { planJourney } from "./api";

afterEach(() => vi.unstubAllGlobals());
it("sends only lat/lon when route origin is a real GPSPosition", async () => {
  const fetchMock = vi
    .fn<typeof fetch>()
    .mockResolvedValue(new Response("{}", { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  const gps = {
    lat: -15.79,
    lon: -47.88,
    accuracy: 25,
    heading: null,
    speed: null,
    timestamp: 1794390000000,
  };
  await planJourney(gps, { lat: -15.8, lon: -47.9 });
  expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body))).toEqual({
    origin: { lat: -15.79, lon: -47.88 },
    destination: { lat: -15.8, lon: -47.9 },
  });
});
