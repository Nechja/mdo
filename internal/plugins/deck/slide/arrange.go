package slide

import "strings"

func leadingHeadings(blocks []Block) (head, rest []Block) {
	i := 0
	for i < len(blocks) && blocks[i].Kind == BlockHeading && blocks[i].Level <= 2 {
		i++
	}
	return blocks[:i], blocks[i:]
}

func ColumnCount(s *Slide) int {
	switch s.Layout {
	case LayoutColumns3:
		return 3
	case LayoutSplit:
		breaks := 0
		for _, b := range s.Blocks {
			if b.Kind == BlockColumnBreak {
				breaks++
			}
		}
		return min(max(2, breaks+1), 4)
	}
	return 1
}

func Columns(blocks []Block, n int) (head []Block, cols [][]Block) {
	head, rest := leadingHeadings(blocks)
	n = max(n, 1)
	var cur []Block
	marked := false
	for _, b := range rest {
		if b.Kind == BlockColumnBreak {
			marked = true
			cols = append(cols, cur)
			cur = nil
			continue
		}
		cur = append(cur, b)
	}
	cols = append(cols, cur)
	if marked {
		for len(cols) > n {
			last := len(cols) - 1
			cols[last-1] = append(cols[last-1], cols[last]...)
			cols = cols[:last]
		}
		for len(cols) < n {
			cols = append(cols, nil)
		}
		return head, cols
	}
	return head, evenColumns(cur, n)
}

func evenColumns(rest []Block, n int) [][]Block {
	if n == 2 {
		for j, b := range rest {
			if visual(b) && j > 0 {
				return [][]Block{rest[:j], rest[j:]}
			}
		}
	}
	if n == 2 && len(rest) == 1 && rest[0].Kind == BlockList && len(rest[0].Items) > 1 {
		return splitList(rest[0], 2)
	}
	if n > 2 && len(rest) == 1 && rest[0].Kind == BlockList && len(rest[0].Items) >= n {
		return splitList(rest[0], n)
	}
	cols := make([][]Block, n)
	per := (len(rest) + n - 1) / n
	for i, b := range rest {
		cols[min(i/max(per, 1), n-1)] = append(cols[min(i/max(per, 1), n-1)], b)
	}
	return cols
}

func splitList(b Block, n int) [][]Block {
	var groups [][]Item
	for _, item := range b.Items {
		if item.Depth == 0 || len(groups) == 0 {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], item)
	}
	cols := make([][]Block, n)
	per := (len(groups) + n - 1) / n
	for i, g := range groups {
		c := min(i/max(per, 1), n-1)
		if len(cols[c]) == 0 {
			part := b
			part.Items = nil
			cols[c] = []Block{part}
		}
		cols[c][0].Items = append(cols[c][0].Items, g...)
	}
	return cols
}

func pictureBlock(b Block) bool {
	return b.Kind == BlockImage || b.Kind == BlockPixels
}

func ImageSplit(blocks []Block) (picture Block, rest []Block, ok bool) {
	for i, b := range blocks {
		if pictureBlock(b) {
			rest = append(append(rest, blocks[:i]...), blocks[i+1:]...)
			return b, dropBreaks(rest), true
		}
	}
	return Block{}, dropBreaks(blocks), false
}

func dropBreaks(blocks []Block) []Block {
	out := blocks[:0:0]
	for _, b := range blocks {
		if b.Kind != BlockColumnBreak {
			out = append(out, b)
		}
	}
	return out
}

func Statement(blocks []Block) (lead Block, rest []Block, ok bool) {
	blocks = dropBreaks(blocks)
	for i, b := range blocks {
		if b.Kind == BlockHeading || b.Kind == BlockParagraph {
			rest = append(append(rest, blocks[:i]...), blocks[i+1:]...)
			return b, rest, true
		}
	}
	return Block{}, blocks, false
}

func QuoteParts(blocks []Block) (quote Block, attribution []Run, rest []Block, ok bool) {
	blocks = dropBreaks(blocks)
	at := -1
	for i, b := range blocks {
		if b.Kind == BlockQuote && b.Callout == "" {
			at = i
			break
		}
	}
	if at < 0 {
		return Block{}, nil, blocks, false
	}
	quote = blocks[at]
	if n := len(quote.Paras); n > 1 && isAttribution(quote.Paras[n-1]) {
		attribution = quote.Paras[n-1]
		quote.Paras = quote.Paras[:n-1]
	}
	for i, b := range blocks {
		switch {
		case i == at:
		case attribution == nil && i == at+1 && b.Kind == BlockParagraph && isAttribution(b.Text):
			attribution = b.Text
		default:
			rest = append(rest, b)
		}
	}
	return quote, trimAttribution(attribution), rest, true
}

func isAttribution(runs []Run) bool {
	t := strings.TrimSpace(plainRuns(runs))
	return strings.HasPrefix(t, "—") || strings.HasPrefix(t, "--") || strings.HasPrefix(t, "– ") || strings.HasPrefix(t, "- ")
}

func trimAttribution(runs []Run) []Run {
	if len(runs) == 0 {
		return nil
	}
	out := append([]Run(nil), runs...)
	t := strings.TrimLeft(out[0].Text, " ")
	for _, dash := range []string{"—", "--", "–", "-"} {
		if rest, ok := strings.CutPrefix(t, dash); ok {
			t = strings.TrimLeft(rest, " ")
			break
		}
	}
	out[0].Text = "— " + t
	return out
}

func Cards(blocks []Block) (head []Block, cards [][]Block) {
	head, rest := leadingHeadings(blocks)
	rest = dropBreaks(rest)
	for _, b := range rest {
		if b.Kind == BlockHeading && b.Level >= 3 {
			cards = append(cards, []Block{b})
			continue
		}
		if len(cards) > 0 {
			cards[len(cards)-1] = append(cards[len(cards)-1], b)
			continue
		}
		if b.Kind == BlockList {
			for _, group := range itemGroups(b) {
				card := b
				card.Items = group
				cards = append(cards, []Block{card})
			}
			continue
		}
		head = append(head, b)
	}
	return head, cards
}

func itemGroups(b Block) [][]Item {
	var groups [][]Item
	for _, item := range b.Items {
		if item.Depth == 0 || len(groups) == 0 {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], item)
	}
	return groups
}

func GridColumns(cards, width int) int {
	n := 3
	switch {
	case cards <= 2:
		n = max(cards, 1)
	case cards == 4:
		n = 2
	case cards >= 7 && width >= 160:
		n = 4
	}
	return n
}
