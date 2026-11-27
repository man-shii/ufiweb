import { render } from "solid-js/web";
import App from "./App";
import "./styles.css";

render(() => <App />, document.getElementById("root")!);

if ("serviceWorker" in navigator && window.isSecureContext) {
  const reg = () => navigator.serviceWorker.register("/sw.js").catch(() => undefined);
  if (document.readyState === "complete") {
    void reg();
  } else {
    window.addEventListener("load", reg, { once: true });
  }
}

