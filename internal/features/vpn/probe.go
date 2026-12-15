package vpn

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

var sites = []string{"www.youtube.com", "discord.com", "open.spotify.com", "telegram.org", "www.twitch.tv"}

func Probe() []string {
	c := http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	results := make([]string, len(sites))
	var group sync.WaitGroup
	for i, host := range sites {
		group.Add(1)
		go func() {
			defer group.Done()
			results[i] = "Нет ответа"
			start := time.Now()
			res, err := c.Get("https://" + host + "/")
			if err != nil {
				return
			}
			defer res.Body.Close()
			if res.StatusCode >= 200 && res.StatusCode < 400 {
				results[i] = fmt.Sprintf("%d мс", time.Since(start).Milliseconds())
			} else {
				results[i] = res.Status
			}
		}()
	}
	group.Wait()
	return results
}
