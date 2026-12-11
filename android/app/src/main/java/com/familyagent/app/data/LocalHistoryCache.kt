package com.familyagent.app.data

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/**
 * Lightweight zero-dependency offline JSON cache in internal app storage so conversations,
 * recent messages, and family space render instantaneously even in a subway or poor signal.
 */
class LocalHistoryCache(private val context: Context) {
    private val cacheRoot = File(context.filesDir, "offline_cache").apply { mkdirs() }

    fun saveConversations(list: List<ConversationItem>) {
        runCatching {
            val arr = JSONArray()
            list.take(60).forEach { c ->
                arr.put(
                    JSONObject()
                        .put("id", c.id)
                        .put("title", c.title)
                        .put("pinned", c.pinned)
                        .put("updated_at", c.updatedAt)
                )
            }
            File(cacheRoot, "conversations.json").writeText(arr.toString())
        }
    }

    fun loadConversations(): List<ConversationItem> {
        return runCatching {
            val f = File(cacheRoot, "conversations.json")
            if (!f.exists()) return emptyList()
            val arr = JSONArray(f.readText())
            List(arr.length()) { i ->
                val o = arr.getJSONObject(i)
                ConversationItem(
                    id = o.getString("id"),
                    title = o.optString("title", "历史对话"),
                    pinned = o.optBoolean("pinned", false),
                    updatedAt = o.optString("updated_at", "")
                )
            }
        }.getOrDefault(emptyList())
    }

    fun saveMessages(convId: String, msgs: List<ChatMessageItem>) {
        if (convId.isBlank()) return
        runCatching {
            val safe = convId.replace(Regex("[^a-zA-Z0-9_-]"), "_")
            val arr = JSONArray()
            msgs.takeLast(120).forEach { m ->
                arr.put(
                    JSONObject()
                        .put("id", m.id)
                        .put("role", m.role)
                        .put("content", m.content)
                        .put("media_summary", m.mediaSummary)
                        .put("local_image_path", m.localImagePath)
                        .put("saved_memory_id", m.savedMemoryId)
                        .put("saved_memory_title", m.savedMemoryTitle)
                        .put("model", m.model)
                        .put("created_at", m.createdAt)
                )
            }
            File(cacheRoot, "msgs_$safe.json").writeText(arr.toString())
        }
    }

    fun loadMessages(convId: String): List<ChatMessageItem> {
        if (convId.isBlank()) return emptyList()
        return runCatching {
            val safe = convId.replace(Regex("[^a-zA-Z0-9_-]"), "_")
            val f = File(cacheRoot, "msgs_$safe.json")
            if (!f.exists()) return emptyList()
            val arr = JSONArray(f.readText())
            List(arr.length()) { i ->
                val o = arr.getJSONObject(i)
                ChatMessageItem(
                    id = o.getString("id"),
                    role = o.getString("role"),
                    content = o.optString("content", ""),
                    mediaSummary = o.optString("media_summary", ""),
                    localImagePath = o.optString("local_image_path", ""),
                    savedMemoryId = o.optString("saved_memory_id", ""),
                    savedMemoryTitle = o.optString("saved_memory_title", ""),
                    model = o.optString("model", ""),
                    createdAt = o.optString("created_at", "")
                )
            }
        }.getOrDefault(emptyList())
    }

    fun clearAll() {
        runCatching {
            cacheRoot.listFiles()?.forEach { it.delete() }
            File(context.filesDir, "sent_thumbs").listFiles()?.forEach { it.delete() }
        }
    }
}
