// Package legal embeds the notices so installed applications can display the
// full license offline, independently of the checkout or packaging layout.
package legal

import _ "embed"

//go:embed LICENSE
var License string

//go:embed NOTICE
var Notice string
