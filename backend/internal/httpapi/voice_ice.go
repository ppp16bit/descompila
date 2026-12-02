package httpapi

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const voiceTURNLifetime = 4 * time.Hour
const defaultVoiceSTUN = "stun:stun.cloudflare.com:3478"

type VoiceICE struct {
	turnURLs []string
	secret   []byte
}

type voiceICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

func LoadVoiceICE(turnURLs, secretFile string) (VoiceICE, error) {
	if turnURLs == "" && secretFile == "" {
		return VoiceICE{}, nil
	}
	if turnURLs == "" || secretFile == "" {
		return VoiceICE{}, errors.New("set both CAMINHO_VOICE_TURN_URLS and CAMINHO_VOICE_TURN_SECRET_FILE")
	}
	urls := strings.FieldsFunc(turnURLs, func(c rune) bool { return c == ',' || c == ' ' })
	if len(urls) == 0 || len(urls) > 4 {
		return VoiceICE{}, errors.New("configure one to four TURN URLs")
	}
	for _, value := range urls {
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "turn" && u.Scheme != "turns") || u.Opaque == "" || len(value) > 512 ||
			strings.ContainsAny(u.Opaque, "@/#") || u.Fragment != "" {
			return VoiceICE{}, errors.New("use turn:host:port or turns:host:port, without credentials in the URL")
		}
		if u.RawQuery != "" && u.RawQuery != "transport=udp" && u.RawQuery != "transport=tcp" {
			return VoiceICE{}, errors.New("TURN URLs only accept transport=udp or transport=tcp")
		}
	}
	secret, err := os.ReadFile(secretFile)
	if err != nil {
		return VoiceICE{}, errors.New("cannot read the TURN shared secret file")
	}
	secret = []byte(strings.TrimSpace(string(secret)))
	if len(secret) < 32 || len(secret) > 512 {
		return VoiceICE{}, errors.New("the TURN shared secret must have 32 to 512 bytes")
	}
	return VoiceICE{turnURLs: urls, secret: secret}, nil
}

func (c VoiceICE) servers(peerID string, now time.Time) []voiceICEServer {
	servers := []voiceICEServer{{URLs: []string{defaultVoiceSTUN}}}
	if len(c.turnURLs) == 0 {
		return servers
	}
	username := strconv.FormatInt(now.Add(voiceTURNLifetime).Unix(), 10) + ":" + peerID
	// coturn's TURN REST API specifies HMAC-SHA1 over the temporary username.
	mac := hmac.New(sha1.New, c.secret)
	_, _ = mac.Write([]byte(username))
	return append(servers, voiceICEServer{
		URLs: c.turnURLs, Username: username, Credential: base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	})
}
