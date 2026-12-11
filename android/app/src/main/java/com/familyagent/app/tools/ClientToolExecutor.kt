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
import android.provider.CalendarContract
import android.provider.Settings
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
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.concurrent.TimeUnit

data class DeviceCoordinates(
    val lat: Double,
    val lng: Double,
    val city: String
)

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
                    "client_set_timer" -> setLocalTimer(call.args)
                    "client_add_calendar_event" -> addCalendarEvent(call.args)
                    "client_dial_or_sms" -> dialOrSms(call.args)
                    "client_open_map" -> openMapOrApp(call.args)
                    "client_open_app" -> openInstalledApp(call.args)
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

    private suspend fun setLocalTimer(args: JSONObject): JSONObject = withContext(Dispatchers.Main) {
        val seconds = args.optInt("seconds", 60).coerceIn(5, 86400)
        val msg = args.optString("message", "FamilyAgent 倒计时")

        val intent = Intent(AlarmClock.ACTION_SET_TIMER).apply {
            putExtra(AlarmClock.EXTRA_LENGTH, seconds)
            putExtra(AlarmClock.EXTRA_MESSAGE, msg)
            putExtra(AlarmClock.EXTRA_SKIP_UI, false)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        try {
            context.startActivity(intent)
            JSONObject()
                .put("ok", true)
                .put("seconds", seconds)
                .put("message", msg)
        } catch (e: Exception) {
            JSONObject().put("error", "系统时钟不支持直接拉起倒计时：${e.message}")
        }
    }

    private suspend fun addCalendarEvent(args: JSONObject): JSONObject = withContext(Dispatchers.Main) {
        val title = args.optString("title").trim().ifBlank { "家庭日程提醒" }
        val startStr = args.optString("start_time").trim()
        val durationMin = args.optInt("duration_minutes", 60).coerceIn(5, 1440)
        val location = args.optString("location").trim()
        val desc = args.optString("description").trim()

        val beginMillis = parseCalendarTimeMillis(startStr)
            ?: (System.currentTimeMillis() + 3600_000L)
        val endMillis = beginMillis + durationMin * 60_000L

        val intent = Intent(Intent.ACTION_INSERT).apply {
            data = CalendarContract.Events.CONTENT_URI
            putExtra(CalendarContract.Events.TITLE, title)
            putExtra(CalendarContract.EXTRA_EVENT_BEGIN_TIME, beginMillis)
            putExtra(CalendarContract.EXTRA_EVENT_END_TIME, endMillis)
            if (location.isNotBlank()) putExtra(CalendarContract.Events.EVENT_LOCATION, location)
            if (desc.isNotBlank()) putExtra(CalendarContract.Events.DESCRIPTION, desc)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        try {
            context.startActivity(intent)
            JSONObject()
                .put("ok", true)
                .put("title", title)
                .put("start_time", startStr)
                .put("note", "已打开系统日历预填页，请点击保存确认")
        } catch (e: Exception) {
            JSONObject().put("error", "未找到系统日历应用：${e.message}")
        }
    }

    private fun parseCalendarTimeMillis(raw: String): Long? {
        if (raw.isBlank()) return null
        val cleaned = raw.trim().replace("T", " ").replace("/", "-")
        val patterns = listOf(
            "yyyy-MM-dd HH:mm:ss",
            "yyyy-MM-dd HH:mm",
            "yyyy-M-d H:mm"
        )
        for (p in patterns) {
            try {
                val ldt = LocalDateTime.parse(cleaned, DateTimeFormatter.ofPattern(p))
                return ldt.atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()
            } catch (_: Exception) {
            }
        }
        return null
    }

    private suspend fun dialOrSms(args: JSONObject): JSONObject = withContext(Dispatchers.Main) {
        val action = args.optString("action", "dial").lowercase().trim()
        val phone = args.optString("phone_number").trim()
        val body = args.optString("body").trim()
        if (phone.isBlank()) {
            return@withContext JSONObject().put("error", "缺少电话号码")
        }
        val intent = if (action == "sms") {
            Intent(Intent.ACTION_SENDTO, Uri.parse("smsto:${Uri.encode(phone)}")).apply {
                if (body.isNotBlank()) putExtra("sms_body", body)
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
        } else {
            Intent(Intent.ACTION_DIAL, Uri.parse("tel:${Uri.encode(phone)}")).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
        }
        try {
            context.startActivity(intent)
            JSONObject()
                .put("ok", true)
                .put("action", action)
                .put("phone_number", phone)
                .put("note", if (action == "sms") "已打开短信草稿，请确认后发送" else "已打开拨号盘，请点击拨打")
        } catch (e: Exception) {
            JSONObject().put("error", "无法打开手机通信应用：${e.message}")
        }
    }

    private suspend fun openInstalledApp(args: JSONObject): JSONObject = withContext(Dispatchers.Main) {
        val rawName = args.optString("app_name").trim()
        val low = rawName.lowercase()
        if (low.isBlank()) {
            return@withContext JSONObject().put("error", "未指定应用名称")
        }

        // System utility intents first
        val systemIntent: Intent? = when {
            low.contains("设置") || low == "settings" -> Intent(Settings.ACTION_SETTINGS)
            low.contains("日历") || low == "calendar" -> Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_APP_CALENDAR)
            low.contains("闹钟") || low.contains("时钟") || low == "clock" -> Intent(AlarmClock.ACTION_SHOW_ALARMS)
            else -> null
        }
        if (systemIntent != null) {
            systemIntent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            return@withContext try {
                context.startActivity(systemIntent)
                JSONObject().put("ok", true).put("opened", rawName)
            } catch (e: Exception) {
                JSONObject().put("error", "无法打开系统应用 $rawName：${e.message}")
            }
        }

        val pkgMap = listOf(
            listOf("微信", "wechat") to "com.tencent.mm",
            listOf("支付宝", "alipay") to "com.eg.android.AlipayGphone",
            listOf("美团", "meituan") to "com.sankuai.meituan",
            listOf("淘宝", "taobao") to "com.taobao.taobao",
            listOf("京东", "jd") to "com.jingdong.app.mall",
            listOf("滴滴", "didi") to "com.sdu.didi.psnger",
            listOf("高德", "amap") to "com.autonavi.minimap",
            listOf("百度地图", "baidu") to "com.baidu.BaiduMap",
            listOf("12306", "铁路") to "com.MobileTicket",
            listOf("抖音", "douyin") to "com.ss.android.ugc.aweme",
            listOf("b站", "bilibili", "哔哩") to "tv.danmaku.bili",
            listOf("携程", "ctrip") to "ctrip.android.view",
            listOf("小红书", "xiaohongshu") to "com.xingin.xhs",
            listOf("qq") to "com.tencent.mobileqq",
            listOf("google maps", "谷歌地图") to "com.google.android.apps.maps",
            listOf("youtube") to "com.google.android.youtube"
        )
        val matchedPkg = pkgMap.firstOrNull { (keys, _) -> keys.any { low.contains(it) } }?.second
            ?: return@withContext JSONObject().put("error", "暂未收录「$rawName」的应用映射，请手动从桌面打开")

        val launch = context.packageManager.getLaunchIntentForPackage(matchedPkg)
            ?: return@withContext JSONObject().put("error", "手机未安装「$rawName」($matchedPkg)")
        launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        try {
            context.startActivity(launch)
            JSONObject().put("ok", true).put("opened", rawName).put("package", matchedPkg)
        } catch (e: Exception) {
            JSONObject().put("error", "启动「$rawName」失败：${e.message}")
        }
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
     * Returns best available device coordinates (fine GPS preferred, coarse network fallback) and city name.
     */
    @SuppressLint("MissingPermission")
    fun detectDeviceCoordinates(): DeviceCoordinates? {
        val hasFine = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
        val hasCoarse = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED
        if (!hasFine && !hasCoarse) return null

        return try {
            val lm = context.getSystemService(Context.LOCATION_SERVICE) as LocationManager
            val providers = buildList {
                if (hasFine) add(LocationManager.GPS_PROVIDER)
                add(LocationManager.NETWORK_PROVIDER)
                add(LocationManager.PASSIVE_PROVIDER)
            }
            val bestLoc = providers
                .mapNotNull { p -> runCatching { lm.getLastKnownLocation(p) }.getOrNull() }
                .maxByOrNull { it.time } ?: return null

            @Suppress("DEPRECATION")
            val addr = runCatching {
                Geocoder(context, Locale.SIMPLIFIED_CHINESE).getFromLocation(bestLoc.latitude, bestLoc.longitude, 1)?.firstOrNull()
            }.getOrNull()
            val city = addr?.locality?.takeIf { it.isNotBlank() }
                ?: addr?.adminArea?.takeIf { it.isNotBlank() }
                ?: ""
            DeviceCoordinates(lat = bestLoc.latitude, lng = bestLoc.longitude, city = city)
        } catch (_: Exception) {
            null
        }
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
