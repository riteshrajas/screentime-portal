package browserext

import "embed"

//go:embed manifest.json background.js content.js blocked.html blocked.css blocked.js popup.html popup.css popup.js
var FS embed.FS
