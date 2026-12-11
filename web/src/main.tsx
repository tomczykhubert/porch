import { render } from "preact";
import { BOOT_ELEMENT_ID, parseBootData } from "./boot";
import type { BootData } from "./generated/api";

function App({ boot }: { boot: BootData }) {
  return (
    <p>
      Porch <small>{boot.version}</small>
    </p>
  );
}

const boot = parseBootData(document.getElementById(BOOT_ELEMENT_ID)?.textContent);
const root = document.getElementById("app");
if (root) render(<App boot={boot} />, root);
