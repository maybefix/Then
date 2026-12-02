// Package samples provides deterministic Japanese performance documents.
package samples

import "strings"

const Letter = "窓を開けると、秋の風が入ってきた。\n\n　「コーヒーを飲みませんか」\n　机の向こうから、そんな声がする。古い本を閉じて、私はゆっくりとうなずいた。\n\n　庭には桔梗が咲いている。薄い雲の下、石畳の上を小さな影が横切った。\n\n　午後の光は、まだ窓辺に残っていた。"

func Text(length int) string {
	block := []rune(Letter + "\n\n")
	var s strings.Builder
	s.Grow(length * 3)
	for i := 0; i < length; i++ {
		s.WriteRune(block[i%len(block)])
	}
	return s.String()
}
