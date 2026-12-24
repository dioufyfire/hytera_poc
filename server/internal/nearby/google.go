package nearby

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dioufyfire/hytera_poc/server/internal/proto"
)

// GoogleGeolocation est l'adresse de l'API Geolocation de Google.
const GoogleGeolocation = "https://www.googleapis.com/geolocation/v1/geolocate"

// Google interroge l'API Geolocation. Ses conditions interdisent de montrer ces positions sur une carte
// autre que la sienne, et de les garder plus de 30 jours : voir position.Google et position.GoogleDays.
//
// Seuls les Wi-Fi et les antennes partent : ni nom, ni numéro de la radio.
func Google(address string) Service {
	client := &http.Client{Timeout: 10 * time.Second}
	return func(ctx context.Context, key string, scan proto.Scan) (Fix, error) {
		type cell struct {
			ID     int `json:"cellId"`
			LAC    int `json:"locationAreaCode"`
			MCC    int `json:"mobileCountryCode"`
			MNC    int `json:"mobileNetworkCode"`
			Signal int `json:"signalStrength,omitempty"`
		}
		type wifi struct {
			MAC    string `json:"macAddress"`
			Signal int    `json:"signalStrength"`
		}
		in := struct {
			ConsiderIP bool   `json:"considerIp"` // l'adresse serait celle du serveur, pas de la radio
			Radio      string `json:"radioType,omitempty"`
			Cells      []cell `json:"cellTowers,omitempty"`
			Wifi       []wifi `json:"wifiAccessPoints,omitempty"`
		}{}
		for _, c := range scan.Cells {
			if c.Radio != scan.Cells[0].Radio {
				continue // un seul type par demande : celui de l'antenne utilisée
			}
			in.Cells = append(in.Cells, cell{c.CID, c.LAC, c.MCC, c.MNC, c.DBm})
		}
		if len(in.Cells) > 0 {
			in.Radio = map[string]string{"gsm": "gsm", "umts": "wcdma", "lte": "lte"}[scan.Cells[0].Radio]
		}
		for _, w := range scan.Wifi {
			in.Wifi = append(in.Wifi, wifi{w.MAC, w.DBm})
		}
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"?key="+url.QueryEscape(key), bytes.NewReader(body))
		if err != nil {
			return Fix{}, errors.New("demande impossible")
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return Fix{}, errors.New("Google injoignable") // err contient l'adresse, donc la clé
		}
		defer res.Body.Close()
		var out struct {
			Location *struct {
				Lat float64 `json:"lat"`
				Lon float64 `json:"lng"`
			} `json:"location"`
			Accuracy float64 `json:"accuracy"`
			Error    struct {
				Message string `json:"message"`
				Errors  []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out) != nil {
			return Fix{}, fmt.Errorf("réponse illisible de Google (%d)", res.StatusCode)
		}
		if res.StatusCode == http.StatusOK && out.Location != nil && out.Accuracy > 0 {
			return Fix{out.Location.Lat, out.Location.Lon, out.Accuracy}, nil
		}
		reason := ""
		if len(out.Error.Errors) > 0 {
			reason = out.Error.Errors[0].Reason
		}
		message := clip(strings.ReplaceAll(out.Error.Message, key, "…"))
		switch {
		case res.StatusCode == http.StatusNotFound:
			return Fix{}, ErrUnknown
		case reason == "userRateLimitExceeded" || res.StatusCode == http.StatusTooManyRequests:
			return Fix{}, errors.New("trop de demandes à Google")
		case reason == "dailyLimitExceeded":
			return Fix{}, refused("quota fixé dans le compte Google atteint")
		case reason == "keyInvalid", res.StatusCode == http.StatusForbidden, strings.Contains(strings.ToLower(message), "api key"):
			return Fix{}, refused("clé refusée par Google : " + message)
		}
		return Fix{}, fmt.Errorf("erreur de Google (%d) : %s", res.StatusCode, message)
	}
}

func clip(s string) string {
	if r := []rune(s); len(r) > 160 {
		return string(r[:160])
	}
	return s
}
