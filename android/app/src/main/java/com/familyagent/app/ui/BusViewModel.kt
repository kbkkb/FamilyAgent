package com.familyagent.app.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.familyagent.app.data.ApiClient
import com.familyagent.app.data.SessionStore
import com.familyagent.app.data.TransitArrivalRoute
import com.familyagent.app.data.TransitFavoriteItem
import com.familyagent.app.data.TransitRouteDetailResult
import com.familyagent.app.data.TransitRouteSummary
import com.familyagent.app.data.TransitStopItem
import com.familyagent.app.tools.ClientToolExecutor
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

data class BusUiState(
    val isLoadingNearby: Boolean = false,
    val isLoadingArrivals: Boolean = false,
    val isLoadingSearch: Boolean = false,
    val isLoadingRoute: Boolean = false,
    val providerFilter: String = "auto", // auto | hk_kmb | amap
    val activeProvider: String = "",
    val city: String = "",
    val lat: Double = 0.0,
    val lng: Double = 0.0,
    val realtimeSupported: Boolean = false,
    val notice: String = "",
    val updatedAt: String = "",
    val errorText: String? = null,
    val nearbyStops: List<TransitStopItem> = emptyList(),
    val selectedStop: TransitStopItem? = null,
    val arrivals: List<TransitArrivalRoute> = emptyList(),
    val favorites: List<TransitFavoriteItem> = emptyList(),
    val showSearchMode: Boolean = false,
    val searchQuery: String = "",
    val searchCity: String = "",
    val searchNotice: String = "",
    val searchStops: List<TransitStopItem> = emptyList(),
    val searchRoutes: List<TransitRouteSummary> = emptyList(),
    val activeRouteDetail: TransitRouteDetailResult? = null,
    val highlightStopId: String = "",
    val highlightStopName: String = ""
)

class BusViewModel(app: Application) : AndroidViewModel(app) {
    private val store = SessionStore(app)
    private val api = ApiClient(store)
    private val locator = ClientToolExecutor(app)

    private val _state = MutableStateFlow(BusUiState())
    val state: StateFlow<BusUiState> = _state.asStateFlow()

    private var autoRefreshJob: Job? = null

    fun initIfNeeded() {
        loadFavorites()
        if (_state.value.selectedStop == null && !_state.value.isLoadingNearby) {
            locateAndLoadNearby()
        }
        startAutoRefresh()
    }

    fun stopAutoRefresh() {
        autoRefreshJob?.cancel()
        autoRefreshJob = null
    }

    private fun startAutoRefresh() {
        if (autoRefreshJob?.isActive == true) return
        autoRefreshJob = viewModelScope.launch {
            while (isActive) {
                delay(25_000L)
                val st = _state.value
                if (st.activeRouteDetail != null && st.activeRouteDetail.realtimeSupported) {
                    refreshActiveRoute(silent = true)
                } else if (st.selectedStop != null && st.realtimeSupported && !st.showSearchMode) {
                    loadStopArrivals(st.selectedStop, silent = true)
                }
            }
        }
    }

    fun setProviderFilter(filter: String) {
        _state.update {
            it.copy(
                providerFilter = filter,
                searchCity = if (filter == "hk_kmb") "香港" else if (it.searchCity == "香港") "" else it.searchCity
            )
        }
        locateAndLoadNearby(explicitProvider = filter)
    }

    fun locateAndLoadNearby(explicitProvider: String? = null) {
        viewModelScope.launch {
            val provFilter = explicitProvider ?: _state.value.providerFilter
            _state.update { it.copy(isLoadingNearby = true, errorText = null) }
            val coords = locator.detectDeviceCoordinates()
            val lat = coords?.lat ?: 0.0
            val lng = coords?.lng ?: 0.0
            val detectedCity = when {
                provFilter == "hk_kmb" -> "香港"
                !coords?.city.isNullOrBlank() -> coords!!.city
                else -> _state.value.searchCity.ifBlank { _state.value.city }
            }
            _state.update { it.copy(lat = lat, lng = lng, city = detectedCity) }

            runCatching { api.fetchNearbyBusStops(lat, lng, detectedCity, provFilter) }
                .onSuccess { res ->
                    val first = res.stops.firstOrNull()
                    _state.update { st ->
                        st.copy(
                            isLoadingNearby = false,
                            activeProvider = res.provider,
                            city = res.city.ifBlank { detectedCity },
                            realtimeSupported = res.realtimeSupported,
                            notice = res.notice,
                            nearbyStops = res.stops,
                            selectedStop = first ?: st.selectedStop
                        )
                    }
                    if (first != null) {
                        loadStopArrivals(first)
                    } else {
                        _state.update { it.copy(arrivals = emptyList()) }
                    }
                }
                .onFailure { e ->
                    _state.update {
                        it.copy(
                            isLoadingNearby = false,
                            errorText = e.message ?: "获取附近公交站失败"
                        )
                    }
                }
        }
    }

    fun selectStop(stop: TransitStopItem) {
        _state.update {
            it.copy(
                selectedStop = stop,
                showSearchMode = false,
                activeRouteDetail = null,
                city = stop.city.ifBlank { it.city }
            )
        }
        loadStopArrivals(stop)
    }

    fun refreshCurrent() {
        val st = _state.value
        if (st.activeRouteDetail != null) {
            refreshActiveRoute(silent = false)
        } else if (st.selectedStop != null) {
            loadStopArrivals(st.selectedStop, silent = false)
        } else {
            locateAndLoadNearby()
        }
    }

    fun loadStopArrivals(stop: TransitStopItem, silent: Boolean = false) {
        viewModelScope.launch {
            if (!silent) {
                _state.update { it.copy(isLoadingArrivals = true, errorText = null) }
            }
            runCatching {
                api.fetchBusStopArrivals(
                    provider = stop.provider.ifBlank { _state.value.activeProvider },
                    stopId = stop.stopId,
                    stopName = stop.name,
                    city = stop.city.ifBlank { _state.value.city },
                    routesHint = stop.routesPreview
                )
            }.onSuccess { res ->
                _state.update { st ->
                    st.copy(
                        isLoadingArrivals = false,
                        activeProvider = res.provider.ifBlank { st.activeProvider },
                        city = res.city.ifBlank { st.city },
                        realtimeSupported = res.realtimeSupported,
                        updatedAt = res.updatedAt,
                        notice = res.notice,
                        arrivals = res.arrivals
                    )
                }
            }.onFailure { e ->
                _state.update {
                    it.copy(
                        isLoadingArrivals = false,
                        errorText = if (silent) it.errorText else (e.message ?: "获取站台班次失败")
                    )
                }
            }
        }
    }

    // --- Search ---

    fun setSearchMode(enabled: Boolean) {
        _state.update { it.copy(showSearchMode = enabled) }
    }

    fun updateSearchQuery(q: String) {
        _state.update { it.copy(searchQuery = q) }
    }

    fun updateSearchCity(c: String) {
        _state.update { it.copy(searchCity = c) }
    }

    fun performSearch() {
        val st = _state.value
        val q = st.searchQuery.trim()
        if (q.isBlank()) return
        viewModelScope.launch {
            _state.update { it.copy(isLoadingSearch = true, errorText = null) }
            val city = st.searchCity.trim().ifBlank { st.city }
            runCatching {
                api.searchBus(
                    query = q,
                    city = city,
                    lat = st.lat,
                    lng = st.lng,
                    provider = st.providerFilter
                )
            }.onSuccess { res ->
                _state.update {
                    it.copy(
                        isLoadingSearch = false,
                        searchNotice = res.notice,
                        searchStops = res.stops,
                        searchRoutes = res.routes
                    )
                }
            }.onFailure { e ->
                _state.update {
                    it.copy(isLoadingSearch = false, errorText = e.message ?: "搜索失败")
                }
            }
        }
    }

    // --- Route Detail ---

    fun openRouteDetail(
        provider: String,
        route: String,
        direction: String = "O",
        serviceType: String = "1",
        city: String = "",
        highlightStopId: String = "",
        highlightStopName: String = ""
    ) {
        viewModelScope.launch {
            _state.update {
                it.copy(
                    isLoadingRoute = true,
                    showSearchMode = false,
                    errorText = null,
                    highlightStopId = highlightStopId,
                    highlightStopName = highlightStopName
                )
            }
            val effectiveCity = city.ifBlank { _state.value.city }
            runCatching {
                api.fetchBusRouteDetail(
                    provider = provider,
                    route = route,
                    direction = direction.ifBlank { "O" },
                    serviceType = serviceType.ifBlank { "1" },
                    city = effectiveCity
                )
            }.onSuccess { det ->
                _state.update { it.copy(isLoadingRoute = false, activeRouteDetail = det) }
            }.onFailure { e ->
                _state.update { it.copy(isLoadingRoute = false, errorText = e.message ?: "获取线路详情失败") }
            }
        }
    }

    fun toggleRouteDirection() {
        val det = _state.value.activeRouteDetail ?: return
        val opp = det.oppositeDirection.ifBlank {
            if (det.direction.equals("I", ignoreCase = true)) "O" else "I"
        }
        openRouteDetail(
            provider = det.provider,
            route = det.route,
            direction = opp,
            serviceType = det.serviceType,
            city = det.city,
            highlightStopId = _state.value.highlightStopId,
            highlightStopName = _state.value.highlightStopName
        )
    }

    private fun refreshActiveRoute(silent: Boolean) {
        val det = _state.value.activeRouteDetail ?: return
        viewModelScope.launch {
            if (!silent) _state.update { it.copy(isLoadingRoute = true) }
            runCatching {
                api.fetchBusRouteDetail(det.provider, det.route, det.direction, det.serviceType, det.city)
            }.onSuccess { updated ->
                _state.update { it.copy(isLoadingRoute = false, activeRouteDetail = updated) }
            }.onFailure { e ->
                _state.update {
                    it.copy(isLoadingRoute = false, errorText = if (silent) it.errorText else e.message)
                }
            }
        }
    }

    fun closeRouteDetail() {
        _state.update { it.copy(activeRouteDetail = null) }
    }

    // --- Favorites ---

    fun loadFavorites() {
        viewModelScope.launch {
            runCatching { api.listTransitFavorites() }
                .onSuccess { list -> _state.update { it.copy(favorites = list) } }
        }
    }

    fun isStopFavorited(stop: TransitStopItem?): TransitFavoriteItem? {
        if (stop == null) return null
        return _state.value.favorites.firstOrNull {
            it.kind == "stop" && it.stopId == stop.stopId && it.provider == stop.provider
        }
    }

    fun isArrivalFavorited(stop: TransitStopItem?, arr: TransitArrivalRoute): TransitFavoriteItem? {
        if (stop == null) return null
        return _state.value.favorites.firstOrNull {
            it.kind == "route_stop" &&
                it.stopId == stop.stopId &&
                it.route.equals(arr.route, ignoreCase = true) &&
                it.direction.equals(arr.direction, ignoreCase = true)
        }
    }

    fun isRouteFavorited(det: TransitRouteDetailResult?): TransitFavoriteItem? {
        if (det == null) return null
        return _state.value.favorites.firstOrNull {
            it.kind == "route" &&
                it.route.equals(det.route, ignoreCase = true) &&
                it.direction.equals(det.direction, ignoreCase = true) &&
                it.provider == det.provider
        }
    }

    fun toggleFavoriteStop(stop: TransitStopItem) {
        val existing = isStopFavorited(stop)
        viewModelScope.launch {
            if (existing != null) {
                runCatching { api.deleteTransitFavorite(existing.id) }
                    .onSuccess { loadFavorites() }
                    .onFailure { e -> _state.update { it.copy(errorText = e.message) } }
            } else {
                runCatching {
                    api.saveTransitFavorite(
                        kind = "stop",
                        provider = stop.provider,
                        city = stop.city.ifBlank { _state.value.city },
                        stopId = stop.stopId,
                        stopName = stop.name,
                        label = stop.name
                    )
                }.onSuccess { loadFavorites() }
                    .onFailure { e -> _state.update { it.copy(errorText = e.message) } }
            }
        }
    }

    fun toggleFavoriteArrival(stop: TransitStopItem, arr: TransitArrivalRoute) {
        val existing = isArrivalFavorited(stop, arr)
        viewModelScope.launch {
            if (existing != null) {
                runCatching { api.deleteTransitFavorite(existing.id) }
                    .onSuccess { loadFavorites() }
                    .onFailure { e -> _state.update { it.copy(errorText = e.message) } }
            } else {
                runCatching {
                    api.saveTransitFavorite(
                        kind = "route_stop",
                        provider = arr.provider.ifBlank { stop.provider },
                        city = stop.city.ifBlank { _state.value.city },
                        stopId = stop.stopId,
                        stopName = stop.name,
                        route = arr.route,
                        direction = arr.direction,
                        serviceType = arr.serviceType,
                        destination = arr.destination,
                        label = "${arr.route} · ${stop.name}"
                    )
                }.onSuccess { loadFavorites() }
                    .onFailure { e -> _state.update { it.copy(errorText = e.message) } }
            }
        }
    }

    fun toggleFavoriteRoute(det: TransitRouteDetailResult) {
        val existing = isRouteFavorited(det)
        viewModelScope.launch {
            if (existing != null) {
                runCatching { api.deleteTransitFavorite(existing.id) }
                    .onSuccess { loadFavorites() }
                    .onFailure { e -> _state.update { it.copy(errorText = e.message) } }
            } else {
                runCatching {
                    api.saveTransitFavorite(
                        kind = "route",
                        provider = det.provider,
                        city = det.city,
                        stopId = "",
                        stopName = "",
                        route = det.route,
                        direction = det.direction,
                        serviceType = det.serviceType,
                        destination = det.destination,
                        label = "${det.route} 往 ${det.destination}"
                    )
                }.onSuccess { loadFavorites() }
                    .onFailure { e -> _state.update { it.copy(errorText = e.message) } }
            }
        }
    }

    fun deleteFavorite(id: String) {
        viewModelScope.launch {
            runCatching { api.deleteTransitFavorite(id) }
                .onSuccess { loadFavorites() }
                .onFailure { e -> _state.update { it.copy(errorText = e.message) } }
        }
    }

    fun openFavorite(fav: TransitFavoriteItem) {
        when (fav.kind) {
            "route" -> openRouteDetail(
                provider = fav.provider,
                route = fav.route,
                direction = fav.direction,
                serviceType = fav.serviceType,
                city = fav.city
            )
            "route_stop" -> {
                val stop = TransitStopItem(
                    stopId = fav.stopId,
                    provider = fav.provider,
                    name = fav.stopName,
                    city = fav.city,
                    routesPreview = listOfNotNull(fav.route.takeIf { it.isNotBlank() })
                )
                selectStop(stop)
            }
            else -> {
                val stop = TransitStopItem(
                    stopId = fav.stopId,
                    provider = fav.provider,
                    name = fav.stopName,
                    city = fav.city
                )
                selectStop(stop)
            }
        }
    }

    fun clearError() {
        _state.update { it.copy(errorText = null) }
    }

    override fun onCleared() {
        stopAutoRefresh()
        super.onCleared()
    }
}
