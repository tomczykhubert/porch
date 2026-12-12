import { BOOT_ELEMENT_ID, parseBootData } from "./boot";

// The page itself is rendered on the server. The client checks the boot data the server sent;
// the search palette (#22) will mount from here.
parseBootData(document.getElementById(BOOT_ELEMENT_ID)?.textContent);
