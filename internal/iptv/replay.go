package iptv

import "time"

// ReplayInfo is a channel's programmes that can be replayed, with what is
// needed to tell whether (and how far back) the channel has catch-up.
type ReplayInfo struct {
	ChannelID  string      `json:"channelId"`
	Name       string      `json:"name"`
	Number     int         `json:"number"`
	Catchup    bool        `json:"catchup"`
	Days       int         `json:"days"`
	Programmes []Programme `json:"programmes"`
}

// ReplayInfo lists a channel's programmes from the last Days days before
// today (whole local days) when it has catch-up; an empty list with
// Catchup false when it has none.
func (m *Manager) ReplayInfo(id string) (ReplayInfo, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.channelLocked(id)
	if !ok {
		return ReplayInfo{}, false
	}
	info := ReplayInfo{ChannelID: c.ID, Name: c.Name, Number: c.Number, Days: c.ReplayDays()}
	if info.Days <= 0 {
		return info, true
	}
	info.Catchup = true
	now := time.Now().UnixMilli()
	from := ReplaySinceMs(info.Days, now)
	for _, p := range m.guideForLocked(c) {
		if p.Start >= from {
			info.Programmes = append(info.Programmes, p)
		}
	}
	if info.Programmes == nil {
		info.Programmes = []Programme{}
	}
	return info, true
}

// Programme finds the programme of a channel that starts at startMs.
func (m *Manager) Programme(id string, startMs int64) (Programme, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.channelLocked(id)
	if !ok {
		return Programme{}, false
	}
	for _, p := range m.guideForLocked(c) {
		if p.Start == startMs {
			return p, true
		}
	}
	return Programme{}, false
}

// NextProgramme finds the programme after the one starting at startMs: the
// next entry of the channel's guide, or the first one starting later when
// that one is no longer listed.
func (m *Manager) NextProgramme(id string, startMs int64) (Programme, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.channelLocked(id)
	if !ok {
		return Programme{}, false
	}
	list := m.guideForLocked(c)
	for i, p := range list {
		if p.Start == startMs {
			if i+1 < len(list) {
				return list[i+1], true
			}
			return Programme{}, false
		}
	}
	for _, p := range list {
		if p.Start > startMs {
			return p, true
		}
	}
	return Programme{}, false
}
