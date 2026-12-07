package com.familyagent.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private sealed class MdBlock {
    data class Heading(val level: Int, val text: String) : MdBlock()
    data class Paragraph(val text: String) : MdBlock()
    data class BulletItem(val indent: Int, val text: String) : MdBlock()
    data class OrderedItem(val number: String, val text: String) : MdBlock()
    data class Quote(val text: String) : MdBlock()
    data class CodeBlock(val lang: String, val code: String) : MdBlock()
    data class Table(val headers: List<String>, val rows: List<List<String>>) : MdBlock()
    data object Divider : MdBlock()
}

@Composable
fun MarkdownText(
    markdown: String,
    fontScale: Float = 1.0f,
    textColor: Color = MaterialTheme.colorScheme.onSurface,
    modifier: Modifier = Modifier
) {
    val blocks = remember(markdown) { parseMarkdownBlocks(markdown) }
    val primaryColor = MaterialTheme.colorScheme.primary
    val codeBg = MaterialTheme.colorScheme.surfaceVariant
    val codeFg = MaterialTheme.colorScheme.onSurfaceVariant
    val borderColor = MaterialTheme.colorScheme.outlineVariant

    val baseSp = 15.5f * fontScale
    val baseLineSp = 23f * fontScale

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        blocks.forEachIndexed { index, block ->
            when (block) {
                is MdBlock.Heading -> {
                    val sizeDelta = when (block.level) {
                        1 -> 4f
                        2 -> 2.5f
                        3 -> 1.5f
                        else -> 0.5f
                    }
                    if (index > 0) Spacer(Modifier.height(2.dp))
                    Text(
                        text = parseInlineMarkdown(block.text, primaryColor, codeBg, codeFg),
                        fontSize = (baseSp + sizeDelta * fontScale).sp,
                        lineHeight = (baseLineSp + sizeDelta * fontScale).sp,
                        fontWeight = FontWeight.Bold,
                        color = if (block.level <= 2) primaryColor else textColor
                    )
                }

                is MdBlock.Paragraph -> {
                    Text(
                        text = parseInlineMarkdown(block.text, primaryColor, codeBg, codeFg),
                        fontSize = baseSp.sp,
                        lineHeight = baseLineSp.sp,
                        color = textColor
                    )
                }

                is MdBlock.BulletItem -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = (block.indent * 12).dp)
                    ) {
                        Text(
                            text = if (block.indent == 0) "• " else "◦ ",
                            fontSize = baseSp.sp,
                            lineHeight = baseLineSp.sp,
                            fontWeight = FontWeight.Bold,
                            color = primaryColor
                        )
                        Text(
                            text = parseInlineMarkdown(block.text, primaryColor, codeBg, codeFg),
                            fontSize = baseSp.sp,
                            lineHeight = baseLineSp.sp,
                            color = textColor,
                            modifier = Modifier.weight(1f)
                        )
                    }
                }

                is MdBlock.OrderedItem -> {
                    Row(modifier = Modifier.fillMaxWidth()) {
                        Text(
                            text = "${block.number}. ",
                            fontSize = baseSp.sp,
                            lineHeight = baseLineSp.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = primaryColor
                        )
                        Text(
                            text = parseInlineMarkdown(block.text, primaryColor, codeBg, codeFg),
                            fontSize = baseSp.sp,
                            lineHeight = baseLineSp.sp,
                            color = textColor,
                            modifier = Modifier.weight(1f)
                        )
                    }
                }

                is MdBlock.Quote -> {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(IntrinsicSize.Min)
                            .clip(RoundedCornerShape(8.dp))
                            .background(codeBg.copy(alpha = 0.55f))
                    ) {
                        Box(
                            modifier = Modifier
                                .width(3.dp)
                                .fillMaxHeight()
                                .background(primaryColor)
                        )
                        Text(
                            text = parseInlineMarkdown(block.text, primaryColor, codeBg, codeFg),
                            fontSize = (baseSp * 0.94f).sp,
                            lineHeight = (baseLineSp * 0.94f).sp,
                            color = codeFg,
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 7.dp)
                        )
                    }
                }

                is MdBlock.CodeBlock -> {
                    Surface(
                        color = codeBg,
                        shape = RoundedCornerShape(10.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column(modifier = Modifier.padding(10.dp)) {
                            if (block.lang.isNotBlank()) {
                                Text(
                                    text = block.lang,
                                    fontSize = (11f * fontScale).sp,
                                    color = primaryColor,
                                    fontWeight = FontWeight.Medium
                                )
                                Spacer(Modifier.height(4.dp))
                            }
                            Text(
                                text = block.code,
                                fontFamily = FontFamily.Monospace,
                                fontSize = (13.5f * fontScale).sp,
                                lineHeight = (19f * fontScale).sp,
                                color = codeFg
                            )
                        }
                    }
                }

                is MdBlock.Table -> {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .border(1.dp, borderColor, RoundedCornerShape(10.dp))
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .background(codeBg.copy(alpha = 0.85f))
                                .padding(horizontal = 8.dp, vertical = 6.dp)
                        ) {
                            block.headers.forEach { cell ->
                                Text(
                                    text = parseInlineMarkdown(cell, primaryColor, codeBg, codeFg),
                                    fontSize = (13f * fontScale).sp,
                                    lineHeight = (18f * fontScale).sp,
                                    fontWeight = FontWeight.Bold,
                                    color = textColor,
                                    modifier = Modifier.weight(1f).padding(end = 4.dp)
                                )
                            }
                        }
                        block.rows.forEach { rowCells ->
                            HorizontalDivider(color = borderColor)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 8.dp, vertical = 6.dp)
                            ) {
                                val cols = maxOf(block.headers.size, rowCells.size)
                                for (c in 0 until cols) {
                                    val cell = rowCells.getOrElse(c) { "" }
                                    Text(
                                        text = parseInlineMarkdown(cell, primaryColor, codeBg, codeFg),
                                        fontSize = (13f * fontScale).sp,
                                        lineHeight = (18f * fontScale).sp,
                                        color = textColor,
                                        modifier = Modifier.weight(1f).padding(end = 4.dp)
                                    )
                                }
                            }
                        }
                    }
                }

                MdBlock.Divider -> {
                    HorizontalDivider(
                        color = borderColor,
                        modifier = Modifier.padding(vertical = 4.dp)
                    )
                }
            }
        }
    }
}

private val headingRegex = Regex("""^(#{1,6})\s*(.+?)\s*#*$""")
private val dividerRegex = Regex("""^([-*_]\s*){3,}$""")
private val bulletRegex = Regex("""^(\s*)[-*+•]\s+(.*)$""")
private val orderedRegex = Regex("""^\s*(\d+)[.)]\s+(.*)$""")
private val tableSepRegex = Regex("""^\|?(\s*:?-+:?\s*\|)+\s*:?-+:?\s*\|?$""")

private fun parseMarkdownBlocks(raw: String): List<MdBlock> {
    val lines = raw.replace("\r\n", "\n").split("\n")
    val out = mutableListOf<MdBlock>()
    val paraBuf = mutableListOf<String>()

    fun flushPara() {
        if (paraBuf.isNotEmpty()) {
            out += MdBlock.Paragraph(paraBuf.joinToString("\n"))
            paraBuf.clear()
        }
    }

    var i = 0
    while (i < lines.size) {
        val line = lines[i]
        val trimmed = line.trim()

        if (trimmed.isEmpty()) {
            flushPara()
            i++
            continue
        }

        // Fenced code block ```
        if (trimmed.startsWith("```")) {
            flushPara()
            val lang = trimmed.removePrefix("```").trim()
            val codeLines = mutableListOf<String>()
            i++
            while (i < lines.size && !lines[i].trim().startsWith("```")) {
                codeLines += lines[i]
                i++
            }
            if (i < lines.size) i++ // skip closing fence
            out += MdBlock.CodeBlock(lang, codeLines.joinToString("\n"))
            continue
        }

        // Markdown table
        if (trimmed.contains("|") && i + 1 < lines.size && tableSepRegex.matches(lines[i + 1].trim())) {
            flushPara()
            val headers = splitTableRow(trimmed)
            i += 2 // skip header + separator
            val rows = mutableListOf<List<String>>()
            while (i < lines.size && lines[i].trim().contains("|") && lines[i].trim().isNotEmpty()) {
                rows += splitTableRow(lines[i].trim())
                i++
            }
            out += MdBlock.Table(headers, rows)
            continue
        }

        // Horizontal rule
        if (dividerRegex.matches(trimmed)) {
            flushPara()
            out += MdBlock.Divider
            i++
            continue
        }

        // Heading # .. ######
        val headingMatch = headingRegex.matchEntire(trimmed)
        if (headingMatch != null) {
            flushPara()
            out += MdBlock.Heading(headingMatch.groupValues[1].length, headingMatch.groupValues[2].trim())
            i++
            continue
        }

        // Blockquote >
        if (trimmed.startsWith(">")) {
            flushPara()
            val quoteLines = mutableListOf<String>()
            while (i < lines.size && lines[i].trim().startsWith(">")) {
                quoteLines += lines[i].trim().removePrefix(">").trim()
                i++
            }
            out += MdBlock.Quote(quoteLines.joinToString("\n"))
            continue
        }

        // Bullet list
        val bulletMatch = bulletRegex.matchEntire(line)
        if (bulletMatch != null) {
            flushPara()
            val indent = (bulletMatch.groupValues[1].length / 2).coerceAtMost(2)
            out += MdBlock.BulletItem(indent, bulletMatch.groupValues[2].trim())
            i++
            continue
        }

        // Ordered list
        val orderedMatch = orderedRegex.matchEntire(line)
        if (orderedMatch != null) {
            flushPara()
            out += MdBlock.OrderedItem(orderedMatch.groupValues[1], orderedMatch.groupValues[2].trim())
            i++
            continue
        }

        paraBuf += trimmed
        i++
    }
    flushPara()
    return out
}

private fun splitTableRow(line: String): List<String> {
    var s = line.trim()
    if (s.startsWith("|")) s = s.substring(1)
    if (s.endsWith("|")) s = s.substring(0, s.length - 1)
    return s.split("|").map { it.trim() }
}

private fun parseInlineMarkdown(
    text: String,
    linkColor: Color,
    codeBg: Color,
    codeFg: Color
): AnnotatedString = buildAnnotatedString {
    var i = 0
    val n = text.length
    while (i < n) {
        // Inline code `code`
        if (text[i] == '`') {
            val end = text.indexOf('`', i + 1)
            if (end > i + 1) {
                withStyle(
                    SpanStyle(
                        fontFamily = FontFamily.Monospace,
                        background = codeBg,
                        color = codeFg
                    )
                ) {
                    append(" ${text.substring(i + 1, end)} ")
                }
                i = end + 1
                continue
            }
        }

        // Bold + Italic ***text***
        if (i + 2 < n && text[i] == '*' && text[i + 1] == '*' && text[i + 2] == '*') {
            val end = text.indexOf("***", i + 3)
            if (end > i + 3) {
                withStyle(SpanStyle(fontWeight = FontWeight.Bold, fontStyle = FontStyle.Italic)) {
                    append(text.substring(i + 3, end))
                }
                i = end + 3
                continue
            }
        }

        // Bold **text** or __text__ (streaming-safe: if unclosed at end of partial stream, still bold cleanly without leaking **)
        if (i + 1 < n && ((text[i] == '*' && text[i + 1] == '*') || (text[i] == '_' && text[i + 1] == '_'))) {
            val marker = text.substring(i, i + 2)
            val end = text.indexOf(marker, i + 2)
            if (end > i + 2) {
                withStyle(SpanStyle(fontWeight = FontWeight.Bold)) {
                    append(parseInlineMarkdown(text.substring(i + 2, end), linkColor, codeBg, codeFg))
                }
                i = end + 2
                continue
            } else {
                // Streaming unclosed **: hide marker and bold remaining fragment smoothly
                val rem = text.substring(i + 2)
                if (rem.isNotEmpty()) {
                    withStyle(SpanStyle(fontWeight = FontWeight.Bold)) {
                        append(rem)
                    }
                }
                break
            }
        }

        // Strikethrough ~~text~~
        if (i + 1 < n && text[i] == '~' && text[i + 1] == '~') {
            val end = text.indexOf("~~", i + 2)
            if (end > i + 2) {
                withStyle(SpanStyle(textDecoration = TextDecoration.LineThrough)) {
                    append(text.substring(i + 2, end))
                }
                i = end + 2
                continue
            }
        }

        // Markdown link [label](url)
        if (text[i] == '[') {
            val closeBracket = text.indexOf(']', i + 1)
            if (closeBracket > i + 1 && closeBracket + 1 < n && text[closeBracket + 1] == '(') {
                val closeParen = text.indexOf(')', closeBracket + 2)
                if (closeParen > closeBracket + 2) {
                    val label = text.substring(i + 1, closeBracket)
                    withStyle(SpanStyle(color = linkColor, textDecoration = TextDecoration.Underline)) {
                        append(label)
                    }
                    i = closeParen + 1
                    continue
                }
            }
        }

        // Italic *text* (only when not followed by whitespace, to avoid math like 2 * 3)
        if (text[i] == '*' && i + 1 < n && !text[i + 1].isWhitespace()) {
            val end = text.indexOf('*', i + 1)
            if (end > i + 1 && !text[end - 1].isWhitespace()) {
                withStyle(SpanStyle(fontStyle = FontStyle.Italic)) {
                    append(text.substring(i + 1, end))
                }
                i = end + 1
                continue
            }
        }

        append(text[i])
        i++
    }
}

/** Strips raw Markdown syntax cleanly when sharing a reply to WeChat or SMS. */
fun stripMarkdownForPlainShare(markdown: String): String {
    return markdown
        .replace(Regex("""(?m)^#{1,6}\s*"""), "")
        .replace(Regex("""\*\*(.+?)\*\*"""), "$1")
        .replace(Regex("""__(.+?)__"""), "$1")
        .replace(Regex("""~~(.+?)~~"""), "$1")
        .replace(Regex("""`([^`]+)`"""), "$1")
        .replace(Regex("""\[(.+?)]\(.+?\)"""), "$1")
        .replace(Regex("""(?m)^\s*[-*]\s+"""), "• ")
        .trim()
}
