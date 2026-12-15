package geminichat

import (
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGeminiToChatJoinsTextPartsVerbatim(t *testing.T) {
	candidates := []dto.GeminiChatCandidate{
		{Index: 0, Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{Text: `{"a`}, {Text: `":1}`}}}},
		{Index: 1, Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{Text: "x"}, {Text: "\n"}, {Text: "y"}}}},
	}
	want := map[int]string{0: `{"a":1}`, 1: "x\ny"}

	response := ResponseGeminiChat2OpenAI("chatcmpl-test", 1, &dto.GeminiChatResponse{Candidates: candidates})
	require.Len(t, response.Choices, 2)
	for _, choice := range response.Choices {
		assert.Equal(t, want[choice.Index], choice.Message.StringContent())
	}

	event, _ := StreamResponseGeminiChat2OpenAI(&dto.GeminiChatResponse{Candidates: candidates})
	require.Len(t, event.Choices, 2)
	for _, choice := range event.Choices {
		assert.Equal(t, want[choice.Index], choice.Delta.GetContentString())
	}
}
