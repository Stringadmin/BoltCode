import { Marked, type Tokens } from 'marked'

const closingQuote: Readonly<Record<string, string>> = {
  '“': '”', '‘': '’', '「': '」', '『': '』', '《': '》', '（': '）',
}

export const replyMarkdown = new Marked({
  tokenizer: {
    emStrong(src) {
      // Adjacent CJK prose can make CommonMark treat quoted bold as literal
      // asterisks. Accept paired quotation marks at the inline tokenizer.
      const match = /^\*\*[ \t]*([“‘「『《（][^*\r\n]*?)[ \t]*\*\*(?!\*)/.exec(src)
      const text = match?.[1]
      if (!text || text.length < 3 || !text.endsWith(closingQuote[text[0]!]!)) return false
      const token: Tokens.Strong = { type: 'strong', raw: match![0], text, tokens: this.lexer.inlineTokens(text) }
      return token
    },
  },
})
