package feishunotify

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/strelov1/freehire/internal/engage/notify"
)

var _ notify.Notifier[notify.Message] = (*Notifier)(nil)

// Notifier renders saved-search digests as plain text for Feishu/Lark.
type Notifier struct {
	client      *Client
	frontendURL string
}

func NewNotifier(client *Client, frontendURL string) *Notifier {
	return &Notifier{client: client, frontendURL: strings.TrimRight(frontendURL, "/")}
}

func (n *Notifier) Send(ctx context.Context, _ string, dest string, message notify.Message) error {
	return n.client.SendText(ctx, dest, n.render(message))
}

// render reserves every section heading and view-all link before listing jobs, so
// the 4000-rune transport bound never cuts off a link or silently drops a count.
func (n *Notifier) render(message notify.Message) string {
	if len(message.Digests) == 0 {
		return ""
	}
	var b strings.Builder
	if len(message.Digests) == 1 {
		d := message.Digests[0]
		heading := fmt.Sprintf("🔔 %d new job%s for %q\n", d.Total, notify.Plural(d.Total), oneLine(d.SavedSearchName))
		if textLen(heading) > maxHeadingLen {
			heading = fmt.Sprintf("🔔 %d new job%s\n", d.Total, notify.Plural(d.Total))
		}
		b.WriteString(heading)
	} else {
		fmt.Fprintf(&b, "🔔 %d new job%s from %d job alerts\n", message.Total(), notify.Plural(message.Total()), len(message.Digests))
	}

	type part struct {
		heading string
		viewAll string
		digest  notify.Digest
	}
	parts := make([]part, 0, len(message.Digests))
	searchTailLen := maxSearchTailLen / len(message.Digests)
	folded := foldedLine(message.Total(), len(message.Digests), n.frontendURL)
	reserve := 0
	used := textLen(b.String())
	for i, d := range message.Digests {
		p := part{digest: d, viewAll: n.viewAllURL(d, searchTailLen)}
		if len(message.Digests) > 1 {
			p.heading = fmt.Sprintf("\n%s · %s\n", oneLine(d.SavedSearchName), notify.JobCount(d.Total))
		}
		cost := textLen(p.heading) + textLen(moreLine(d.Total, p.viewAll))
		if i < len(message.Digests)-1 && used+reserve+cost+textLen(folded) > MaxMessageLen ||
			i == len(message.Digests)-1 && used+reserve+cost > MaxMessageLen {
			break
		}
		reserve += cost
		parts = append(parts, p)
	}

	foldedJobs := 0
	for _, d := range message.Digests[len(parts):] {
		foldedJobs += d.Total
	}
	if rest := len(message.Digests) - len(parts); rest > 0 {
		folded = foldedLine(foldedJobs, rest, n.frontendURL)
		reserve += textLen(folded)
	} else {
		folded = ""
	}
	for _, p := range parts {
		b.WriteString(p.heading)
		reserve -= textLen(p.heading) + textLen(moreLine(p.digest.Total, p.viewAll))
		used += textLen(p.heading)
		shown := 0
		for _, job := range p.digest.Listed() {
			line := n.jobLine(job)
			if used+textLen(line)+textLen(moreLine(p.digest.Total, p.viewAll))+reserve > MaxMessageLen {
				break
			}
			b.WriteString(line)
			used += textLen(line)
			shown++
		}
		if more := p.digest.Total - shown; more > 0 {
			tail := moreLine(more, p.viewAll)
			b.WriteString(tail)
			used += textLen(tail)
		}
	}
	b.WriteString(folded)
	return b.String()
}

func (n *Notifier) jobLine(job notify.DigestJob) string {
	var b strings.Builder
	fmt.Fprintf(&b, "• %s", oneLine(job.Title))
	if job.Company != "" {
		fmt.Fprintf(&b, " — %s", oneLine(job.Company))
	}
	if salary := job.SalaryString(); salary != "" {
		fmt.Fprintf(&b, " · %s", oneLine(salary))
	}
	fmt.Fprintf(&b, "\n  %s/jobs/%s?utm_source=feishu-bot\n", n.frontendURL, job.Slug)
	return b.String()
}

func (n *Notifier) viewAllURL(d notify.Digest, searchTailLen int) string {
	if d.Overflowed() {
		if url := n.frontendURL + d.SearchPath("feishu-bot"); textLen(url) <= searchTailLen {
			return url
		}
		return n.frontendURL + "/my/notifications/searches"
	}
	if d.NotificationID == 0 {
		return n.frontendURL + "/my/notifications"
	}
	return n.frontendURL + "/my/notifications/" + strconv.FormatInt(d.NotificationID, 10) + "/jobs?utm_source=feishu-bot"
}

func moreLine(more int, viewAllURL string) string {
	if more <= 0 {
		return ""
	}
	return fmt.Sprintf("\n+ %d more: %s\n", more, viewAllURL)
}

func foldedLine(jobs, alerts int, frontendURL string) string {
	return fmt.Sprintf("\n\n+ %s in %d more job alert%s: %s/my/notifications", notify.JobCount(jobs), alerts, notify.Plural(alerts), frontendURL)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func textLen(text string) int {
	return len([]rune(text))
}

const (
	maxSearchTailLen = 1024
	maxHeadingLen    = MaxMessageLen / 4
)
