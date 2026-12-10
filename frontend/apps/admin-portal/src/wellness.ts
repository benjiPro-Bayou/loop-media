// Wellness safeguard for reviewers of graphic content (admin 13, ADR
// 0026): videos in this portal play in grayscale and stay blurred until
// the reviewer hovers or focuses them. On by default; the choice is kept
// per browser, since it protects the person at this screen.
const KEY = "loop.admin.wellness";

export function wellnessOn(): boolean {
  try {
    return localStorage.getItem(KEY) !== "off";
  } catch {
    return true;
  }
}

export function applyWellness(on: boolean = wellnessOn()) {
  document.documentElement.dataset.wellness = on ? "on" : "off";
}

export function setWellness(on: boolean) {
  try {
    localStorage.setItem(KEY, on ? "on" : "off");
  } catch {
    // Storage blocked: the setting lasts for this page only.
  }
  applyWellness(on);
}
