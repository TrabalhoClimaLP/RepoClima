import {
  Cloud,
  CloudDrizzle,
  CloudFog,
  CloudLightning,
  CloudRain,
  CloudSnow,
  CloudSun,
  Moon,
  Sun,
} from "lucide-react";
export function WeatherIcon({
  code,
  isDay = true,
  size = 22,
}: {
  code?: number;
  isDay?: boolean;
  size?: number;
}) {
  const Icon =
    code === undefined
      ? Cloud
      : code >= 95
        ? CloudLightning
        : (code >= 71 && code <= 77) || code === 85 || code === 86
          ? CloudSnow
          : (code >= 61 && code <= 67) || (code >= 80 && code <= 82)
            ? CloudRain
            : code >= 51 && code <= 57
              ? CloudDrizzle
              : code === 45 || code === 48
                ? CloudFog
                : code === 3
                  ? Cloud
                  : code === 0
                    ? isDay
                      ? Sun
                      : Moon
                    : CloudSun;
  return <Icon size={size} strokeWidth={1.7} aria-hidden="true" />;
}
