package com.familyagent.app.ui

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.DirectionsBus
import androidx.compose.material.icons.filled.MyLocation
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.StarOutline
import androidx.compose.material.icons.filled.SwapHoriz
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.InputChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.lifecycle.viewmodel.compose.viewModel
import com.familyagent.app.data.TransitArrivalRoute
import com.familyagent.app.data.TransitFavoriteItem
import com.familyagent.app.data.TransitRouteDetailResult
import com.familyagent.app.data.TransitRouteStopPoint
import com.familyagent.app.data.TransitRouteSummary
import com.familyagent.app.data.TransitStopItem
import com.familyagent.app.ui.theme.GlassBadge
import com.familyagent.app.ui.theme.GlassCard
import com.familyagent.app.ui.theme.GlassCircleButton
import com.familyagent.app.ui.theme.LiquidGlassBackdrop
import com.familyagent.app.ui.theme.LiquidPrimaryButton
import com.familyagent.app.ui.theme.LiquidSegmentedBar
import com.familyagent.app.ui.theme.LiquidTokens
import com.familyagent.app.ui.theme.LiquidTopBar
import com.familyagent.app.ui.theme.liquidFillBrush
import com.familyagent.app.ui.theme.liquidRimBrush
import com.familyagent.app.ui.theme.liquidSapphireBrush
import com.familyagent.app.ui.theme.liquidTextFieldColors

@Composable
fun BusScreen(
    fontScale: Float,
    onBack: () -> Unit,
    onAskAi: (String) -> Unit,
    busVm: BusViewModel = viewModel()
) {
    val context = LocalContext.current
    val state by busVm.state.collectAsState()
    val snackbarHost = remember { SnackbarHostState() }
    var pendingDeleteFav by remember { mutableStateOf<TransitFavoriteItem?>(null) }

    val locPermLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions()
    ) { _ ->
        busVm.locateAndLoadNearby()
    }

    LaunchedEffect(Unit) {
        val hasFine = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
        val hasCoarse = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED
        if (!hasFine && !hasCoarse) {
            locPermLauncher.launch(
                arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)
            )
        }
        busVm.initIfNeeded()
    }

    DisposableEffect(Unit) {
        onDispose { busVm.stopAutoRefresh() }
    }

    LaunchedEffect(state.errorText) {
        val err = state.errorText
        if (!err.isNullOrBlank()) {
            snackbarHost.showSnackbar(err)
            busVm.clearError()
        }
    }

    val routeDetail = state.activeRouteDetail
    if (routeDetail != null) {
        RouteDetailScreen(
            detail = routeDetail,
            isLoading = state.isLoadingRoute,
            fontScale = fontScale,
            highlightStopId = state.highlightStopId,
            highlightStopName = state.highlightStopName,
            isFavorited = busVm.isRouteFavorited(routeDetail) != null,
            onBack = { busVm.closeRouteDetail() },
            onRefresh = { busVm.refreshCurrent() },
            onFlipDirection = { busVm.toggleRouteDirection() },
            onToggleFavorite = { busVm.toggleFavoriteRoute(routeDetail) },
            onSelectStop = { pt ->
                busVm.selectStop(
                    TransitStopItem(
                        stopId = pt.stopId,
                        provider = routeDetail.provider,
                        name = pt.name,
                        lat = pt.lat,
                        lng = pt.lng,
                        city = routeDetail.city,
                        routesPreview = listOf(routeDetail.route)
                    )
                )
            },
            onAskAi = {
                val curStop = state.highlightStopName.ifBlank { state.selectedStop?.name.orEmpty() }
                val prompt = if (curStop.isNotBlank()) {
                    "帮我分析一下从「$curStop」坐 ${routeDetail.route} 路（往 ${routeDetail.destination}）的大致出行时间、换乘注意事项，顺便结合当前天气给点建议。"
                } else {
                    "帮我介绍一下 ${routeDetail.city} ${routeDetail.route} 路公交（${routeDetail.origin} → ${routeDetail.destination}）的运营和出行注意事项。"
                }
                onAskAi(prompt)
            },
            onOpenExternalRealtime = { app ->
                openExternalBusApp(context, app, routeDetail.city, routeDetail.route, state.selectedStop?.name.orEmpty())
            }
        )
        return
    }

    val modeKeys = listOf("auto", "hk_kmb", "amap")
    val modeLabels = listOf("自动识别", "香港实时", "中国大陆")
    val selectedModeIdx = modeKeys.indexOf(state.providerFilter).coerceAtLeast(0)

    LiquidGlassBackdrop {
        Scaffold(
            containerColor = Color.Transparent,
            snackbarHost = { SnackbarHost(snackbarHost) },
            topBar = {
                val sub = if (state.showSearchMode) "支持按站名或线路号检索"
                else buildString {
                    append(state.city.ifBlank { "自动定位" })
                    if (state.updatedAt.isNotBlank()) append(" · ${state.updatedAt}")
                }
                LiquidTopBar(
                    title = if (state.showSearchMode) "搜车站 / 查线路" else "实时公交看板",
                    subtitle = sub,
                    navigation = {
                        GlassCircleButton(onClick = {
                            if (state.showSearchMode) busVm.setSearchMode(false) else onBack()
                        }) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", modifier = Modifier.size(19.dp))
                        }
                    },
                    actions = {
                        if (!state.showSearchMode) {
                            GlassCircleButton(onClick = { busVm.setSearchMode(true) }, size = 35.dp) {
                                Icon(Icons.Default.Search, contentDescription = "换站或搜车", modifier = Modifier.size(18.dp))
                            }
                            GlassCircleButton(onClick = { busVm.locateAndLoadNearby() }, size = 35.dp) {
                                Icon(Icons.Default.MyLocation, contentDescription = "重新定位", modifier = Modifier.size(18.dp))
                            }
                            GlassCircleButton(onClick = { busVm.refreshCurrent() }, size = 35.dp) {
                                Icon(Icons.Default.Refresh, contentDescription = "刷新", modifier = Modifier.size(18.dp))
                            }
                        }
                    }
                )
            }
        ) { padding ->
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding)
                    .navigationBarsPadding()
            ) {
                if (state.isLoadingNearby || state.isLoadingArrivals || state.isLoadingSearch || state.isLoadingRoute) {
                    LinearProgressIndicator(
                        color = LiquidTokens.SapphireEnd,
                        trackColor = Color.Transparent,
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp)
                    )
                }

                LiquidSegmentedBar(
                    options = modeLabels,
                    selectedIndex = selectedModeIdx,
                    onSelect = { idx -> busVm.setProviderFilter(modeKeys[idx]) },
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp)
                )

                if (state.showSearchMode) {
                    BusSearchPane(
                        state = state,
                        fontScale = fontScale,
                        onQueryChange = { busVm.updateSearchQuery(it) },
                        onCityChange = { busVm.updateSearchCity(it) },
                        onSearch = { busVm.performSearch() },
                        onSelectStop = { stop -> busVm.selectStop(stop) },
                        onSelectRoute = { rt ->
                            busVm.openRouteDetail(
                                provider = rt.provider,
                                route = rt.route,
                                direction = rt.direction,
                                serviceType = rt.serviceType,
                                city = rt.city
                            )
                        }
                    )
                } else {
                    BusDashboardBody(
                        state = state,
                        fontScale = fontScale,
                        busVm = busVm,
                        onRequestDeleteFav = { pendingDeleteFav = it },
                        onOpenSearch = { busVm.setSearchMode(true) },
                        onAskAi = onAskAi,
                        onOpenExternal = { app, route, stopName ->
                            openExternalBusApp(context, app, state.city, route, stopName)
                        }
                    )
                }
            }
        }
    }

    pendingDeleteFav?.let { fav ->
        AlertDialog(
            onDismissRequest = { pendingDeleteFav = null },
            containerColor = Color(0xF5F7FAFE),
            shape = RoundedCornerShape(26.dp),
            title = { Text("移除该条收藏？", fontWeight = FontWeight.Bold) },
            text = { Text("确认从常用公交收藏中移除「${fav.label.ifBlank { fav.stopName.ifBlank { fav.route } }}」吗？") },
            confirmButton = {
                Button(
                    onClick = {
                        busVm.deleteFavorite(fav.id)
                        pendingDeleteFav = null
                    },
                    shape = RoundedCornerShape(999.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = LiquidTokens.CoralEnd, contentColor = Color.White)
                ) { Text("确认移除") }
            },
            dismissButton = { TextButton(onClick = { pendingDeleteFav = null }) { Text("取消") } }
        )
    }
}

@Composable
private fun BusDashboardBody(
    state: BusUiState,
    fontScale: Float,
    busVm: BusViewModel,
    onRequestDeleteFav: (TransitFavoriteItem) -> Unit,
    onOpenSearch: () -> Unit,
    onAskAi: (String) -> Unit,
    onOpenExternal: (app: String, route: String, stopName: String) -> Unit
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        if (state.favorites.isNotEmpty()) {
            item {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        text = "我的收藏 (${state.favorites.size})",
                        style = MaterialTheme.typography.labelMedium,
                        fontWeight = FontWeight.Bold,
                        color = LiquidTokens.InkSecondary,
                        modifier = Modifier.padding(horizontal = 4.dp)
                    )
                    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        items(state.favorites, key = { it.id }) { fav ->
                            val title = when (fav.kind) {
                                "route" -> "🚌 ${fav.route}${if (fav.destination.isNotBlank()) " → ${fav.destination.take(6)}" else ""}"
                                "route_stop" -> "⭐ ${fav.route} · ${fav.stopName.take(8)}"
                                else -> "📍 ${fav.stopName.take(10)}"
                            }
                            InputChip(
                                selected = state.selectedStop?.stopId == fav.stopId && fav.stopId.isNotBlank(),
                                onClick = { busVm.openFavorite(fav) },
                                shape = RoundedCornerShape(999.dp),
                                label = { Text(title, maxLines = 1) },
                                trailingIcon = {
                                    Icon(
                                        Icons.Default.Close,
                                        contentDescription = "删除收藏",
                                        modifier = Modifier.size(15.dp).clickable { onRequestDeleteFav(fav) }
                                    )
                                }
                            )
                        }
                    }
                }
            }
        }

        // Hero Nearest / Selected Stop Card
        item {
            val stop = state.selectedStop
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(24.dp),
                highlighted = true,
                elevation = 14.dp,
                contentPadding = PaddingValues(18.dp)
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                            val titleText = if (stop != null && stop.distanceM > 0) {
                                "${stop.name} · 距${stop.distanceM}m"
                            } else {
                                stop?.name ?: "未定位到附近公交站"
                            }
                            Text(
                                text = titleText,
                                fontSize = (18.5f * fontScale).sp,
                                fontWeight = FontWeight.ExtraBold,
                                color = LiquidTokens.InkPrimary,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis
                            )
                            if (stop != null) {
                                val meta = buildList {
                                    add(if (state.realtimeSupported) "实时到站自动刷新" else "经停线路视图")
                                    if (state.arrivals.isNotEmpty()) add("共 ${state.arrivals.size} 条班次")
                                }.joinToString(" · ")
                                Text(meta, fontSize = 12.5.sp, color = LiquidTokens.InkSecondary)
                            }
                        }
                        if (stop != null) {
                            val isFav = busVm.isStopFavorited(stop) != null
                            IconButton(onClick = { busVm.toggleFavoriteStop(stop) }) {
                                Icon(
                                    imageVector = if (isFav) Icons.Default.Star else Icons.Default.StarOutline,
                                    contentDescription = if (isFav) "取消收藏车站" else "收藏本站",
                                    tint = if (isFav) LiquidTokens.AmberStar else LiquidTokens.InkMuted,
                                    modifier = Modifier.size(26.dp)
                                )
                            }
                        }
                    }

                    if (state.nearbyStops.size > 1) {
                        LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            items(state.nearbyStops, key = { "${it.provider}_${it.stopId}" }) { ns ->
                                val active = ns.stopId == stop?.stopId
                                val shape = RoundedCornerShape(999.dp)
                                Text(
                                    text = if (ns.distanceM > 0) "${ns.name.take(9)} ${ns.distanceM}m" else ns.name.take(10),
                                    fontSize = 12.sp,
                                    fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                    color = if (active) LiquidTokens.SapphireText else LiquidTokens.InkSecondary,
                                    maxLines = 1,
                                    modifier = Modifier
                                        .clip(shape)
                                        .background(if (active) LiquidTokens.SapphireSoft else Color(0x52CBD8E8))
                                        .border(0.8.dp, if (active) LiquidTokens.SapphireStart.copy(alpha = 0.45f) else Color.White.copy(alpha = 0.6f), shape)
                                        .clickable { busVm.selectStop(ns) }
                                        .padding(horizontal = 11.dp, vertical = 5.dp)
                                )
                            }
                        }
                    }

                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(
                            onClick = onOpenSearch,
                            shape = RoundedCornerShape(999.dp),
                            border = BorderStroke(0.9.dp, Color(0x5C94A9C4)),
                            modifier = Modifier.weight(1f),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp)
                        ) {
                            Icon(Icons.Default.Search, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("换站 / 查车", fontSize = 13.sp)
                        }
                        if (stop != null) {
                            OutlinedButton(
                                onClick = {
                                    onAskAi("我现在在「${stop.name}」公交站附近，帮我结合周边线路和当前天气给点出行建议。")
                                },
                                shape = RoundedCornerShape(999.dp),
                                border = BorderStroke(0.9.dp, Color(0x5C94A9C4)),
                                modifier = Modifier.weight(1f),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp)
                            ) {
                                Icon(Icons.Default.AutoAwesome, contentDescription = null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("问 AI 怎么坐", fontSize = 13.sp)
                            }
                        }
                    }
                }
            }
        }

        if (state.notice.isNotBlank()) {
            item {
                Surface(
                    color = Color(0xB8E7F1FC),
                    shape = RoundedCornerShape(16.dp),
                    border = BorderStroke(0.8.dp, Color.White.copy(alpha = 0.85f)),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Text(
                        text = "💡 ${state.notice}",
                        style = MaterialTheme.typography.bodySmall,
                        color = LiquidTokens.InkSecondary,
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 9.dp)
                    )
                }
            }
        }

        if (state.arrivals.isEmpty() && !state.isLoadingNearby && !state.isLoadingArrivals) {
            item {
                GlassCard(modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(26.dp)) {
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Icon(Icons.Default.DirectionsBus, contentDescription = null, modifier = Modifier.size(42.dp), tint = LiquidTokens.InkMuted)
                        Text("暂未拉取到当前车站的经停班次", fontWeight = FontWeight.Bold, color = LiquidTokens.InkPrimary)
                        Text(
                            "可点上方「换站 / 查车」搜索站名或线路号，或切换香港/大陆模式。",
                            style = MaterialTheme.typography.bodySmall,
                            color = LiquidTokens.InkSecondary
                        )
                        LiquidPrimaryButton(onClick = onOpenSearch, height = 42.dp) {
                            Text("搜车站 / 查线路", fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }
        } else {
            items(
                items = state.arrivals,
                key = { "${it.provider}_${it.route}_${it.direction}_${it.serviceType}_${it.destination}" }
            ) { arr ->
                val activeStop = state.selectedStop
                val isFav = busVm.isArrivalFavorited(activeStop, arr) != null
                ArrivalRouteCard(
                    arr = arr,
                    fontScale = fontScale,
                    isFavorited = isFav,
                    isMainland = arr.provider != "hk_kmb" && arr.provider != "hk_ctb",
                    onOpenRoute = {
                        busVm.openRouteDetail(
                            provider = arr.provider.ifBlank { state.activeProvider },
                            route = arr.route,
                            direction = arr.direction,
                            serviceType = arr.serviceType,
                            city = state.city,
                            highlightStopId = activeStop?.stopId.orEmpty(),
                            highlightStopName = activeStop?.name.orEmpty()
                        )
                    },
                    onToggleFav = {
                        if (activeStop != null) busVm.toggleFavoriteArrival(activeStop, arr)
                    },
                    onJumpExternal = { app ->
                        onOpenExternal(app, arr.route, activeStop?.name.orEmpty())
                    }
                )
            }
        }

        item { Spacer(Modifier.height(14.dp)) }
    }
}

@Composable
private fun ArrivalRouteCard(
    arr: TransitArrivalRoute,
    fontScale: Float,
    isFavorited: Boolean,
    isMainland: Boolean,
    onOpenRoute: () -> Unit,
    onToggleFav: () -> Unit,
    onJumpExternal: (String) -> Unit
) {
    val firstEta = arr.etas.firstOrNull { it.minutes >= 0 }
    GlassCard(
        onClick = onOpenRoute,
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        elevation = 9.dp,
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp)
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        val badgeShape = RoundedCornerShape(999.dp)
                        Box(
                            modifier = Modifier
                                .clip(badgeShape)
                                .background(liquidSapphireBrush())
                                .border(0.8.dp, Color.White.copy(alpha = 0.45f), badgeShape)
                                .padding(horizontal = 14.dp, vertical = 4.dp)
                        ) {
                            Text(
                                text = arr.route,
                                fontSize = (16f * fontScale).sp,
                                fontWeight = FontWeight.ExtraBold,
                                color = Color.White
                            )
                        }
                        if (arr.company.isNotBlank()) {
                            GlassBadge(text = arr.company)
                        }
                    }
                    val routeSubtitle = when {
                        arr.origin.isNotBlank() && arr.destination.isNotBlank() -> "${arr.origin} → ${arr.destination}"
                        arr.destination.isNotBlank() -> "往 ${arr.destination}"
                        else -> "${arr.route} 路公交"
                    }
                    Text(
                        text = routeSubtitle,
                        fontSize = (14.5f * fontScale).sp,
                        fontWeight = FontWeight.Medium,
                        color = LiquidTokens.InkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    val extra = listOf(
                        if (arr.startTime.isNotBlank() && arr.endTime.isNotBlank()) "首末班 ${arr.startTime}-${arr.endTime}" else "",
                        arr.fare
                    ).filter { it.isNotBlank() }.joinToString(" · ")
                    if (extra.isNotBlank()) {
                        Text(extra, fontSize = 11.5.sp, color = LiquidTokens.InkMuted)
                    }
                }

                Spacer(Modifier.width(8.dp))
                Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    if (firstEta != null) {
                        Text(
                            text = if (firstEta.minutes == 0) "即将进站" else "${firstEta.minutes} 分钟",
                            fontSize = (19f * fontScale).sp,
                            fontWeight = FontWeight.ExtraBold,
                            color = if (firstEta.isRealtime) LiquidTokens.EmeraldLive else LiquidTokens.SapphireText
                        )
                        val nextFew = arr.etas.drop(1).filter { it.minutes >= 0 }.take(2)
                            .joinToString(" · ") { if (it.minutes == 0) "进站" else "${it.minutes}分" }
                        val subRight = buildString {
                            if (firstEta.stopsAway >= 0) append("${firstEta.stopsAway}站 ")
                            if (nextFew.isNotBlank()) append("下班 $nextFew")
                            else if (firstEta.etaTime.isNotBlank()) append(firstEta.etaTime)
                        }
                        if (subRight.isNotBlank()) {
                            Text(subRight, style = MaterialTheme.typography.labelSmall, color = LiquidTokens.InkMuted)
                        }
                    } else if (arr.etas.isNotEmpty() && arr.etas.first().remark.isNotBlank()) {
                        Text(arr.etas.first().remark, style = MaterialTheme.typography.labelMedium, color = LiquidTokens.InkMuted)
                    } else {
                        Text("线路图 ›", fontSize = 14.sp, color = LiquidTokens.SapphireText, fontWeight = FontWeight.Bold)
                    }
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    MiniGlassPill(text = "沿途站点", onClick = onOpenRoute)
                    if (isMainland && firstEta == null) {
                        MiniGlassPill(text = "高德实时", showExternal = true, onClick = { onJumpExternal("amap") })
                        MiniGlassPill(text = "车来了", onClick = { onJumpExternal("chelaile") })
                    }
                }
                IconButton(onClick = onToggleFav, modifier = Modifier.size(30.dp)) {
                    Icon(
                        imageVector = if (isFavorited) Icons.Default.Star else Icons.Default.StarOutline,
                        contentDescription = if (isFavorited) "取消收藏班次" else "收藏班次",
                        tint = if (isFavorited) LiquidTokens.AmberStar else LiquidTokens.InkMuted,
                        modifier = Modifier.size(20.dp)
                    )
                }
            }
        }
    }
}

@Composable
private fun MiniGlassPill(text: String, showExternal: Boolean = false, onClick: () -> Unit) {
    val shape = RoundedCornerShape(999.dp)
    Row(
        modifier = Modifier
            .clip(shape)
            .background(Color.White.copy(alpha = 0.72f))
            .border(0.7.dp, Color(0x4A94A9C4), shape)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(3.dp)
    ) {
        Text(text, fontSize = 11.5.sp, fontWeight = FontWeight.Medium, color = LiquidTokens.InkSecondary)
        if (showExternal) {
            Icon(Icons.AutoMirrored.Filled.OpenInNew, contentDescription = null, modifier = Modifier.size(12.dp), tint = LiquidTokens.InkSecondary)
        }
    }
}

@Composable
private fun BusSearchPane(
    state: BusUiState,
    fontScale: Float,
    onQueryChange: (String) -> Unit,
    onCityChange: (String) -> Unit,
    onSearch: () -> Unit,
    onSelectStop: (TransitStopItem) -> Unit,
    onSelectRoute: (TransitRouteSummary) -> Unit
) {
    val fieldShape = RoundedCornerShape(15.dp)
    val fColors = liquidTextFieldColors()
    Column(
        modifier = Modifier.fillMaxSize().padding(horizontal = 14.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(
                value = state.searchCity,
                onValueChange = onCityChange,
                label = { Text("城市") },
                placeholder = { Text(state.city.ifBlank { "自动" }) },
                singleLine = true,
                shape = fieldShape,
                colors = fColors,
                modifier = Modifier.width(96.dp)
            )
            OutlinedTextField(
                value = state.searchQuery,
                onValueChange = onQueryChange,
                label = { Text("站名或线路号") },
                placeholder = { Text("1A / M191 / 科技园") },
                singleLine = true,
                shape = fieldShape,
                colors = fColors,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                keyboardActions = KeyboardActions(onSearch = { onSearch() }),
                modifier = Modifier.weight(1f)
            )
            LiquidPrimaryButton(onClick = onSearch, enabled = state.searchQuery.isNotBlank(), height = 46.dp) {
                Text("搜", fontWeight = FontWeight.Bold)
            }
        }

        if (state.searchNotice.isNotBlank()) {
            Text("💡 ${state.searchNotice}", style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
        }

        LazyColumn(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            if (state.searchRoutes.isNotEmpty()) {
                item {
                    Text("匹配公交线路", style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.Bold, color = LiquidTokens.SapphireText)
                }
                items(
                    items = state.searchRoutes,
                    key = { "${it.provider}_${it.route}_${it.direction}_${it.serviceType}_${it.destination}" }
                ) { rt ->
                    GlassCard(onClick = { onSelectRoute(rt) }, modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(14.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(liquidSapphireBrush())
                                    .padding(horizontal = 12.dp, vertical = 4.dp)
                            ) {
                                Text(rt.route, fontSize = (15f * fontScale).sp, fontWeight = FontWeight.Bold, color = Color.White)
                            }
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = if (rt.origin.isNotBlank() && rt.destination.isNotBlank()) "${rt.origin} → ${rt.destination}"
                                    else "往 ${rt.destination.ifBlank { rt.route }}",
                                    fontSize = (14.5f * fontScale).sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                val meta = listOf(rt.company, rt.city, if (rt.startTime.isNotBlank()) "${rt.startTime}-${rt.endTime}" else "", rt.fare)
                                    .filter { it.isNotBlank() }
                                    .joinToString(" · ")
                                if (meta.isNotBlank()) {
                                    Text(meta, style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkMuted)
                                }
                            }
                            Text("线路图 ›", style = MaterialTheme.typography.labelMedium, color = LiquidTokens.SapphireText, fontWeight = FontWeight.Bold)
                        }
                    }
                }
            }

            if (state.searchStops.isNotEmpty()) {
                item {
                    Spacer(Modifier.height(4.dp))
                    Text("匹配公交车站", style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.Bold, color = LiquidTokens.SapphireText)
                }
                items(
                    items = state.searchStops,
                    key = { "${it.provider}_${it.stopId}_${it.name}" }
                ) { st ->
                    GlassCard(onClick = { onSelectStop(st) }, modifier = Modifier.fillMaxWidth(), contentPadding = PaddingValues(14.dp)) {
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(st.name, fontSize = (15.5f * fontScale).sp, fontWeight = FontWeight.Bold)
                            Text(
                                text = if (st.routesPreview.isNotEmpty()) "经停：${st.routesPreview.take(8).joinToString(" / ")}"
                                else "${st.city} · 点击查看经停实时班次",
                                style = MaterialTheme.typography.bodySmall,
                                color = LiquidTokens.InkSecondary,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RouteDetailScreen(
    detail: TransitRouteDetailResult,
    isLoading: Boolean,
    fontScale: Float,
    highlightStopId: String,
    highlightStopName: String,
    isFavorited: Boolean,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onFlipDirection: () -> Unit,
    onToggleFavorite: () -> Unit,
    onSelectStop: (TransitRouteStopPoint) -> Unit,
    onAskAi: () -> Unit,
    onOpenExternalRealtime: (String) -> Unit
) {
    val isMainland = detail.provider != "hk_kmb" && detail.provider != "hk_ctb"
    LiquidGlassBackdrop {
        Scaffold(
            containerColor = Color.Transparent,
            topBar = {
                LiquidTopBar(
                    title = "${detail.route} 路线路图",
                    subtitle = "${detail.company} · ${detail.city}${if (detail.updatedAt.isNotBlank()) " · ${detail.updatedAt}" else ""}",
                    navigation = {
                        GlassCircleButton(onClick = onBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", modifier = Modifier.size(19.dp))
                        }
                    },
                    actions = {
                        GlassCircleButton(onClick = onFlipDirection, size = 35.dp) {
                            Icon(Icons.Default.SwapHoriz, contentDescription = "换方向", modifier = Modifier.size(18.dp))
                        }
                        GlassCircleButton(onClick = onToggleFavorite, size = 35.dp) {
                            Icon(
                                imageVector = if (isFavorited) Icons.Default.Star else Icons.Default.StarOutline,
                                contentDescription = "收藏线路",
                                tint = if (isFavorited) LiquidTokens.AmberStar else LiquidTokens.InkPrimary,
                                modifier = Modifier.size(18.dp)
                            )
                        }
                        GlassCircleButton(onClick = onRefresh, size = 35.dp) {
                            Icon(Icons.Default.Refresh, contentDescription = "刷新", modifier = Modifier.size(18.dp))
                        }
                    }
                )
            },
            bottomBar = {
                val barShape = RoundedCornerShape(26.dp)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .navigationBarsPadding()
                        .padding(horizontal = 12.dp, vertical = 10.dp)
                        .shadow(14.dp, barShape, ambientColor = LiquidTokens.ShadowCool, spotColor = LiquidTokens.ShadowCool)
                        .clip(barShape)
                        .background(liquidFillBrush())
                        .border(1.dp, liquidRimBrush(strong = true), barShape)
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    LiquidPrimaryButton(onClick = onAskAi, height = 42.dp, modifier = Modifier.weight(1f)) {
                        Icon(Icons.Default.AutoAwesome, contentDescription = null, modifier = Modifier.size(17.dp))
                        Spacer(Modifier.width(6.dp))
                        Text("问 AI 乘车建议", fontSize = 13.5.sp, fontWeight = FontWeight.Bold)
                    }
                    if (isMainland) {
                        OutlinedButton(onClick = { onOpenExternalRealtime("amap") }, shape = RoundedCornerShape(999.dp)) {
                            Text("高德")
                        }
                        OutlinedButton(onClick = { onOpenExternalRealtime("chelaile") }, shape = RoundedCornerShape(999.dp)) {
                            Text("车来了")
                        }
                    }
                }
            }
        ) { padding ->
            Column(modifier = Modifier.fillMaxSize().padding(padding)) {
                if (isLoading) {
                    LinearProgressIndicator(color = LiquidTokens.SapphireEnd, trackColor = Color.Transparent, modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp))
                }

                GlassCard(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 6.dp),
                    highlighted = true,
                    contentPadding = PaddingValues(16.dp)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
                        Text(
                            text = if (detail.origin.isNotBlank() && detail.destination.isNotBlank()) {
                                "${detail.origin}  →  ${detail.destination}"
                            } else {
                                "开往 ${detail.destination.ifBlank { detail.route }}"
                            },
                            fontSize = (16.5f * fontScale).sp,
                            fontWeight = FontWeight.ExtraBold,
                            color = LiquidTokens.InkPrimary
                        )
                        val meta = buildList {
                            add("共 ${detail.stops.size} 站")
                            if (detail.startTime.isNotBlank() && detail.endTime.isNotBlank()) add("首末班 ${detail.startTime}-${detail.endTime}")
                            if (detail.fare.isNotBlank()) add("票价 ${detail.fare}")
                            if (detail.realtimeSupported) add("🚌 实时到站已标注")
                        }.joinToString(" · ")
                        Text(meta, style = MaterialTheme.typography.bodySmall, color = LiquidTokens.InkSecondary)
                    }
                }

                if (detail.notice.isNotBlank()) {
                    Text(
                        text = "💡 ${detail.notice}",
                        style = MaterialTheme.typography.bodySmall,
                        color = LiquidTokens.InkSecondary,
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp)
                    )
                }

                if (detail.stops.isEmpty()) {
                    Box(modifier = Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                        GlassCard(modifier = Modifier.padding(24.dp)) {
                            Text(
                                text = "当前数据源未返回该线路的沿途站点，可点下方按钮一键跳转高德/车来了查看。",
                                style = MaterialTheme.typography.bodyMedium,
                                color = LiquidTokens.InkSecondary
                            )
                        }
                    }
                } else {
                    GlassCard(
                        modifier = Modifier.weight(1f).fillMaxWidth().padding(horizontal = 14.dp, vertical = 6.dp),
                        contentPadding = PaddingValues(vertical = 8.dp, horizontal = 10.dp)
                    ) {
                        LazyColumn(modifier = Modifier.fillMaxSize()) {
                            items(detail.stops, key = { "${it.seq}_${it.stopId}_${it.name}" }) { pt ->
                                val isCurrent = (highlightStopId.isNotBlank() && pt.stopId == highlightStopId) ||
                                    (highlightStopName.isNotBlank() && pt.name.contains(highlightStopName))
                                val isFirst = pt.seq == detail.stops.first().seq
                                val isLast = pt.seq == detail.stops.last().seq

                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(14.dp))
                                        .background(if (isCurrent) LiquidTokens.SapphireSoft else Color.Transparent)
                                        .clickable { onSelectStop(pt) }
                                        .padding(horizontal = 8.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(28.dp)
                                            .clip(CircleShape)
                                            .background(
                                                when {
                                                    pt.busApproaching -> Brush.linearGradient(listOf(Color(0xFF14B8A6), LiquidTokens.EmeraldLive))
                                                    isCurrent -> liquidSapphireBrush()
                                                    isFirst || isLast -> SolidBrushCompat(Color(0xFF475569))
                                                    else -> SolidBrushCompat(Color(0xFFE2EBF5))
                                                }
                                            ),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Text(
                                            text = pt.seq.toString(),
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.Bold,
                                            color = if (pt.busApproaching || isCurrent || isFirst || isLast) Color.White else LiquidTokens.InkSecondary
                                        )
                                    }
                                    Spacer(Modifier.width(12.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            Text(
                                                text = pt.name,
                                                fontSize = (15f * fontScale).sp,
                                                fontWeight = if (isCurrent || pt.busApproaching) FontWeight.Bold else FontWeight.Normal,
                                                color = LiquidTokens.InkPrimary,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                            if (isCurrent) {
                                                GlassBadge(text = "当前站", containerColor = LiquidTokens.SapphireEnd, contentColor = Color.White, borderColor = Color.Transparent)
                                            }
                                        }
                                        if (pt.busApproaching) {
                                            Text("🚌 车辆即将到达本站", style = MaterialTheme.typography.labelSmall, color = LiquidTokens.EmeraldLive, fontWeight = FontWeight.SemiBold)
                                        }
                                    }
                                    if (pt.nextEtaText.isNotBlank()) {
                                        GlassBadge(
                                            text = pt.nextEtaText,
                                            containerColor = if (pt.busApproaching) LiquidTokens.EmeraldLive else LiquidTokens.EmeraldSoft,
                                            contentColor = if (pt.busApproaching) Color.White else LiquidTokens.EmeraldLive,
                                            borderColor = Color.Transparent
                                        )
                                    }
                                }
                                if (!isLast) {
                                    HorizontalDivider(modifier = Modifier.padding(start = 48.dp), thickness = 0.6.dp, color = LiquidTokens.Hairline)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

private fun SolidBrushCompat(color: Color): Brush = Brush.linearGradient(listOf(color, color))

private fun openExternalBusApp(context: Context, target: String, city: String, route: String, stopName: String) {
    val keyword = listOf(city, route, stopName).filter { it.isNotBlank() }.joinToString(" ")
    if (target == "chelaile") {
        val launch = context.packageManager.getLaunchIntentForPackage("com.ygkj.chelaile.standard")
        if (launch != null) {
            launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(launch)
            return
        }
        Toast.makeText(context, "未安装车来了，改用高德地图查看", Toast.LENGTH_SHORT).show()
    }
    val amapIntent = Intent(
        Intent.ACTION_VIEW,
        Uri.parse("androidamap://poi?sourceApplication=FamilyAgent&keywords=${Uri.encode(keyword)}")
    ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    try {
        context.startActivity(amapIntent)
    } catch (_: Exception) {
        val web = Intent(
            Intent.ACTION_VIEW,
            Uri.parse("https://ditu.amap.com/search?query=${Uri.encode(keyword)}")
        ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        runCatching { context.startActivity(web) }
    }
}
