import { createRoot } from "react-dom/client";
import { registerSW } from "virtual:pwa-register";
import App from "./App";
import { installDemoGps } from "./lib/demoGps";
import "./styles.css";

registerSW({ immediate: true });
installDemoGps();
createRoot(document.getElementById("root")!).render(<App />);
