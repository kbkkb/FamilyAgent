package com.familyagent.app.tools

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.location.Geocoder
import android.location.LocationManager
import android.net.Uri
import android.provider.AlarmClock
import androidx.core.content.ContextCompat
import com.familyagent.app.data.ClientToolCall
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale
import java.util.concurrent.TimeUnit

class ClientToolExecutor(private val context: Context) {

    @Volatile
    private var stationNameToCode: Map<String, String> = emptyMap()

    @Volatile
    private var stationCodeToName: Map<String, String> = emptyMap()

    suspend fun executeAll(calls: List<ClientToolCall>): JSONArray {
        val arr = JSONArray()
        for (call in calls) {
            val item = JSONObject()
                .put("call_id", call.callId)
                .put("name", call.name)
            try {
                val res = when (call.name) {
                    "client_query_12306" -> query12306(call.args)
                    "client_set_alarm" -> setLocalAlarm(call.args)
                    "client_open_map", "client_open_app" -> openMapOrApp(call.args)
                    else -> JSONObject().put("error", "不支持的端侧工具: ${call.name}")
                }
                item.put("result", res)
            } catch (e: Exception) {
                item.put("result", JSONObject())
                item.put("error", e.message ?: "端侧执行失败")
            }
            arr.put(item)
        }
        return arr
    }

    /**
     * Queries China Railway 12306 nationwide directly from the phone's local network.
     */
    private suspend fun query12306(args: JSONObject): JSONObject = withContext(Dispatchers.IO) {
        val fromName = args.optString("from_station").trim()
        val toName = args.optString("to_station").trim()
        val trainDate = args.optString("train_date").trim()
        val highSpeedOnly = args.optBoolean("high_speed_only", true)

        if (fromName.isBlank() || toName.isBlank() || trainDate.isBlank()) {
            return@withContext JSONObject().put("error", "缺少出发站、到达站或日期")
        }

        val cookieStore = HashMap<String, List<Cookie>>()
        val http = OkHttpClient.Builder()
            .connectTimeout(12, TimeUnit.SECONDS)
            .readTimeout(15, TimeUnit.SECONDS)
            .cookieJar(object : CookieJar {
                override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
                    val prev = cookieStore[url.host].orEmpty().associateBy { it.name }.toMutableMap()
                    for (c in cookies) prev[c.name] = c
                    cookieStore[url.host] = prev.values.toList()
                }

                override fun loadForRequest(url: HttpUrl): List<Cookie> {
                    return cookieStore[url.host].orEmpty()
                }
            })
            .build()

        val ua = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"

        if (stationNameToCode.isEmpty()) {
            val stReq = Request.Builder()
                .url("https://kyfw.12306.cn/otn/resources/js/framework/station_name.js")
                .header("User-Agent", ua)
                .build()
            http.newCall(stReq).execute().use { resp ->
                val text = resp.body?.string().orEmpty()
                val regex = Regex("@[^|]+\\|([^|]+)\\|([A-Z]+)\\|")
                val n2c = HashMap<String, String>(3500)
                val c2n = HashMap<String, String>(3500)
                regex.findAll(text).forEach { m ->
                    val name = m.groupValues[1]
                    val code = m.groupValues[2]
                    n2c[name] = code
                    c2n[code] = name
                }
                stationNameToCode = n2c
                stationCodeToName = c2n
            }
        }

        val fromCode = resolveStationCode(fromName)
            ?: return@withContext JSONObject().put("error", "未在 12306 站名表中找到出发站：$fromName")
        val toCode = resolveStationCode(toName)
            ?: return@withContext JSONObject().put("error", "未在 12306 站名表中找到到达站：$toName")

        val initReq = Request.Builder()
            .url("https://kyfw.12306.cn/otn/leftTicket/init")
            .header("User-Agent", ua)
            .build()
        http.newCall(initReq).execute().close()

        val endpoints = listOf("queryG", "query", "queryZ", "queryA")
        var lastError = "12306 返回为空"
        for (ep in endpoints) {
            val qUrl = "https://kyfw.12306.cn/otn/leftTicket/$ep" +
                "?leftTicketDTO.train_date=$trainDate" +
                "&leftTicketDTO.from_station=$fromCode" +
                "&leftTicketDTO.to_station=$toCode" +
                "&purpose_codes=ADULT"
            val req = Request.Builder()
                .url(qUrl)
                .header("User-Agent", ua)
                .header("Referer", "https://kyfw.12306.cn/otn/leftTicket/init")
                .header("X-Requested-With", "XMLHttpRequest")
                .header("Accept", "application/json, text/javascript, */*; q=0.01")
                .build()

            try {
                http.newCall(req).execute().use { resp ->
                    val body = resp.body?.string().orEmpty()
                    if (!resp.isSuccessful || !body.trimStart().startsWith("{")) {
                        lastError = "endpoint $ep status=${resp.code}"
                        return@use
                    }
                    val root = JSONObject(body)
                    val data = root.optJSONObject("data") ?: return@use
                    val rows = data.optJSONArray("result") ?: return@use
                    val mapObj = data.optJSONObject("map")

                    val trains = JSONArray()
                    for (i in 0 until rows.length()) {
                        val parts = rows.getString(i).split("|")
                        if (parts.size <= 32) continue
                        val trainNo = parts[3]
                        if (highSpeedOnly && !(trainNo.startsWith("G") || trainNo.startsWith("D") || trainNo.startsWith("C"))) {
                            continue
                        }
                        val depCode = parts[6]
                        val arrCode = parts[7]
                        val depStation = mapObj?.optString(depCode).takeUnless { it.isNullOrBlank() }
                            ?: stationCodeToName[depCode] ?: depCode
                        val arrStation = mapObj?.optString(arrCode).takeUnless { it.isNullOrBlank() }
                            ?: stationCodeToName[arrCode] ?: arrCode

                        trains.put(
                            JSONObject()
                                .put("train_no", trainNo)
                                .put("from_station", depStation)
                                .put("to_station", arrStation)
                                .put("depart", parts[8])
                                .put("arrive", parts[9])
                                .put("duration", parts[10])
                                .put("can_book", parts[11])
                                .put("second_class", parts[30].ifBlank { "--" })
                                .put("first_class", parts[31].ifBlank { "--" })
                                .put("business_class", parts[32].ifBlank { "--" })
                        )
                        if (trains.length() >= 15) break
                    }

                    return@withContext JSONObject()
                        .put("date", trainDate)
                        .put("query_from", "$fromName($fromCode)")
                        .put("query_to", "$toName($toCode)")
                        .put("total_matched_rows", rows.length())
                        .put("trains", trains)
                }
            } catch (e: Exception) {
                lastError = e.message ?: ep
            }
        }
        JSONObject().put("error", "查询 12306 失败：$lastError")
    }

    private fun resolveStationCode(raw: String): String? {
        val cleaned = raw.trim().removeSuffix("站")
        stationNameToCode[cleaned]?.let { return it }
        stationNameToCode[raw.trim()]?.let { return it }
        return stationNameToCode.entries.firstOrNull { it.key.contains(cleaned) }?.value
    }

    private suspend fun setLocalAlarm(args: JSONObject): JSONObject = withContext(Dispatchers.Main) {
        val hour = args.optInt("hour", 8).coerceIn(0, 23)
        val minute = args.optInt("minute", 0).coerceIn(0, 59)
        val msg = args.optString("message", "FamilyAgent 提醒")

        val intent = Intent(AlarmClock.ACTION_SET_ALARM).apply {
            putExtra(AlarmClock.EXTRA_HOUR, hour)
            putExtra(AlarmClock.EXTRA_MINUTES, minute)
            putExtra(AlarmClock.EXTRA_MESSAGE, msg)
            putExtra(AlarmClock.EXTRA_SKIP_UI, false)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        context.startActivity(intent)
        JSONObject()
            .put("ok", true)
            .put("scheduled", "%02d:%02d".format(hour, minute))
            .put("message", msg)
    }

    private suspend fun openMapOrApp(args: JSONObject): JSONObject = withContext(Dispatchers.Main) {
        val app = args.optString("app", "auto").lowercase().trim()
        val dest = args.optString("destination").trim()
        val intent = when (app) {
            "12306" -> context.packageManager.getLaunchIntentForPackage("com.MobileTicket")
                ?: Intent(Intent.ACTION_VIEW, Uri.parse("https://www.12306.cn"))
            "amap" -> {
                if (dest.isNotBlank()) {
                    Intent(Intent.ACTION_VIEW, Uri.parse("androidamap://poi?sourceApplication=FamilyAgent&keywords=${Uri.encode(dest)}"))
                } else {
                    context.packageManager.getLaunchIntentForPackage("com.autonavi.minimap")
                        ?: Intent(Intent.ACTION_VIEW, Uri.parse("https://uri.amap.com/"))
                }
            }
            "google_maps" -> Intent(
                Intent.ACTION_VIEW,
                Uri.parse("geo:0,0?q=${Uri.encode(dest)}")
            ).apply { setPackage("com.google.android.apps.maps") }
            else -> Intent(
                Intent.ACTION_VIEW,
                Uri.parse("geo:0,0?q=${Uri.encode(dest)}")
            )
        }
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        try {
            context.startActivity(intent)
        } catch (_: Exception) {
            // Universal web fallback if specific map app isn't installed
            val fallback = Intent(
                Intent.ACTION_VIEW,
                Uri.parse("https://www.google.com/maps/search/?api=1&query=${Uri.encode(dest)}")
            ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(fallback)
        }
        JSONObject().put("opened", app).put("destination", dest)
    }

    /**
     * Resolves coarse device location to a generic city/region label (worldwide, never hardcoded to a specific city).
     */
    @SuppressLint("MissingPermission")
    fun detectCoarseLocationLabel(): String {
        val granted = ContextCompat.checkSelfPermission(
            context,
            Manifest.permission.ACCESS_COARSE_LOCATION
        ) == PackageManager.PERMISSION_GRANTED
        if (!granted) return ""

        return try {
            val lm = context.getSystemService(Context.LOCATION_SERVICE) as LocationManager
            val providers = listOf(LocationManager.NETWORK_PROVIDER, LocationManager.GPS_PROVIDER, LocationManager.PASSIVE_PROVIDER)
            val loc = providers.firstNotNullOfOrNull { p ->
                runCatching { lm.getLastKnownLocation(p) }.getOrNull()
            } ?: return ""

            @Suppress("DEPRECATION")
            val addrs = runCatching {
                Geocoder(context, Locale.getDefault()).getFromLocation(loc.latitude, loc.longitude, 1)
            }.getOrNull()
            val a = addrs?.firstOrNull()
            if (a != null) {
                listOfNotNull(a.countryName, a.adminArea, a.locality)
                    .distinct()
                    .joinToString(" ")
                    .ifBlank { "%.2f,%.2f".format(loc.latitude, loc.longitude) }
            } else {
                "%.2f,%.2f".format(loc.latitude, loc.longitude)
            }
        } catch (_: Exception) {
            ""
        }
    }
}
