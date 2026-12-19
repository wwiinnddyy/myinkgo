package dev.mygo

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Color
import android.view.MotionEvent
import android.view.View
import android.widget.FrameLayout
import androidx.ink.authoring.InProgressStrokeId
import androidx.ink.authoring.InProgressStrokesFinishedListener
import androidx.ink.authoring.InProgressStrokesView
import androidx.ink.brush.Brush
import androidx.ink.brush.StockBrushes
import androidx.ink.strokes.Stroke
import androidx.input.motionprediction.MotionEventPredictor
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin

// AndroidInkPlugin provides Option A from mygo#3770: Jetpack Ink
// (InProgressStrokesView + MotionEventPredictor) renders the ultra-low-latency
// wet stroke on Android while forwarding exact historical samples back to Go so
// myinkgo stays the single source of truth for dry tiles, editing, undo/redo,
// and .myink persistence.
class AndroidInkPlugin : MyGoPlugin {
    private companion object {
        const val PLUGIN_ID = "myinkgo_androidink"
        const val VIEW_TYPE = "myinkgo_wet_ink"
        const val DEFAULT_EPSILON = 0.05f
    }

    private class Holder(val id: Long, context: Context) {
        val container = FrameLayout(context)
        val wetView = InProgressStrokesView(context)
        val predictor: MotionEventPredictor = MotionEventPredictor.newInstance(wetView)
        val density: Float = context.resources.displayMetrics.density.coerceAtLeast(1f)

        var enabled: Boolean = true
        var fingerDrawing: Boolean = true
        var brush: Brush = Brush.createWithColorInt(
            family = StockBrushes.pressurePen(),
            colorInt = Color.argb(255, 24, 34, 52),
            size = 5f * density,
            epsilon = DEFAULT_EPSILON,
        )

        var activePointerId: Int = MotionEvent.INVALID_POINTER_ID
        var activeStrokeId: InProgressStrokeId? = null
        val finishedIds = HashSet<InProgressStrokeId>()
        var disposed = false

        val finishedListener = object : InProgressStrokesFinishedListener {
            override fun onStrokesFinished(strokes: Map<InProgressStrokeId, Stroke>) {
                if (disposed) return
                // Hold the finished wet stroke until Go acknowledges dry-tile
                // commit via "clearFinished", avoiding a blank-frame flicker.
                finishedIds.addAll(strokes.keys)
                PluginHost.emit(PLUGIN_ID, "finished", mapOf("id" to id, "count" to strokes.size))
            }
        }

        init {
            container.setBackgroundColor(Color.TRANSPARENT)
            container.addView(
                wetView,
                FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.MATCH_PARENT,
                    FrameLayout.LayoutParams.MATCH_PARENT,
                ),
            )
            wetView.addFinishedStrokesListener(finishedListener)
            attachTouch()
        }

        @SuppressLint("ClickableViewAccessibility")
        private fun attachTouch() {
            wetView.setOnTouchListener { _, event ->
                if (!enabled || disposed) return@setOnTouchListener false
                predictor.record(event)
                val action = event.actionMasked
                val actionIdx = event.actionIndex
                val pointerId = event.getPointerId(actionIdx)

                when (action) {
                    MotionEvent.ACTION_DOWN -> {
                        val toolType = event.getToolType(actionIdx)
                        if (toolType == MotionEvent.TOOL_TYPE_FINGER && !fingerDrawing) {
                            return@setOnTouchListener false
                        }
                        if (activeStrokeId != null) {
                            cancelActive(event)
                        }
                        activePointerId = pointerId
                        activeStrokeId = wetView.startStroke(event, pointerId, brush)
                        wetView.parent?.requestDisallowInterceptTouchEvent(true)
                        emitSamples(event, actionIdx, "press", includeHistory = false)
                        true
                    }
                    MotionEvent.ACTION_POINTER_DOWN -> {
                        // A second contact landed: yield to multi-touch pan/pinch.
                        if (activeStrokeId != null) {
                            cancelActive(event)
                            wetView.parent?.requestDisallowInterceptTouchEvent(false)
                        }
                        false
                    }
                    MotionEvent.ACTION_MOVE -> {
                        val strokeId = activeStrokeId ?: return@setOnTouchListener false
                        val idx = event.findPointerIndex(activePointerId)
                        if (idx < 0) return@setOnTouchListener false
                        val predicted = predictor.predict()
                        try {
                            wetView.addToStroke(event, activePointerId, strokeId, predicted)
                        } finally {
                            predicted?.recycle()
                        }
                        emitSamples(event, idx, "move", includeHistory = true)
                        true
                    }
                    MotionEvent.ACTION_UP -> {
                        val strokeId = activeStrokeId ?: return@setOnTouchListener false
                        if (pointerId != activePointerId) return@setOnTouchListener false
                        emitSamples(event, actionIdx, "release", includeHistory = true)
                        wetView.finishStroke(event, pointerId, strokeId)
                        activeStrokeId = null
                        activePointerId = MotionEvent.INVALID_POINTER_ID
                        wetView.parent?.requestDisallowInterceptTouchEvent(false)
                        true
                    }
                    MotionEvent.ACTION_POINTER_UP -> {
                        if (pointerId != activePointerId) return@setOnTouchListener false
                        val strokeId = activeStrokeId ?: return@setOnTouchListener false
                        emitSamples(event, actionIdx, "release", includeHistory = true)
                        wetView.finishStroke(event, pointerId, strokeId)
                        activeStrokeId = null
                        activePointerId = MotionEvent.INVALID_POINTER_ID
                        wetView.parent?.requestDisallowInterceptTouchEvent(false)
                        true
                    }
                    MotionEvent.ACTION_CANCEL -> {
                        if (activeStrokeId != null) {
                            cancelActive(event)
                            wetView.parent?.requestDisallowInterceptTouchEvent(false)
                            return@setOnTouchListener true
                        }
                        false
                    }
                    else -> false
                }
            }
        }

        private fun cancelActive(event: MotionEvent?) {
            val strokeId = activeStrokeId
            activeStrokeId = null
            activePointerId = MotionEvent.INVALID_POINTER_ID
            if (strokeId != null && event != null) {
                wetView.cancelStroke(strokeId, event)
            }
            val arr = JSONArray().put(JSONObject().put("kind", "cancel"))
            PluginHost.emit(PLUGIN_ID, "samples", mapOf("id" to id, "samples" to arr))
        }

        fun cancelFromGo() {
            val strokeId = activeStrokeId
            activeStrokeId = null
            activePointerId = MotionEvent.INVALID_POINTER_ID
            if (strokeId != null) {
                val now = android.os.SystemClock.uptimeMillis()
                val ev = MotionEvent.obtain(now, now, MotionEvent.ACTION_CANCEL, 0f, 0f, 0)
                try {
                    wetView.cancelStroke(strokeId, ev)
                } finally {
                    ev.recycle()
                }
            }
            clearFinished()
        }

        fun clearFinished() {
            if (finishedIds.isNotEmpty()) {
                val copy = finishedIds.toSet()
                finishedIds.clear()
                wetView.removeFinishedStrokes(copy)
            }
        }

        fun updateBrush(args: JSONObject) {
            enabled = args.optBoolean("enabled", true)
            fingerDrawing = args.optBoolean("fingerDrawing", true)
            val kind = args.optString("kind", "pen")
            val tip = args.optString("tip", "round")
            val argb = args.optInt("color", Color.argb(255, 24, 34, 52))
            val widthDIP = args.optDouble("width", 5.0).toFloat()
            val scale = args.optDouble("scale", 1.0).toFloat().coerceAtLeast(0.05f)
            val sizePx = (widthDIP * density * scale).coerceAtLeast(1f)
            val family = when {
                kind == "highlighter" -> StockBrushes.highlighter()
                tip == "marker" -> StockBrushes.marker()
                else -> StockBrushes.pressurePen()
            }
            brush = Brush.createWithColorInt(
                family = family,
                colorInt = argb,
                size = sizePx,
                epsilon = DEFAULT_EPSILON,
            )
            // Disable hit interception when non-drawing tool is active so MyGo
            // handles eraser, selection, and pan gestures underneath.
            wetView.visibility = if (enabled) View.VISIBLE else View.GONE
        }

        private fun emitSamples(event: MotionEvent, idx: Int, finalKind: String, includeHistory: Boolean) {
            val out = JSONArray()
            val device = when (event.getToolType(idx)) {
                MotionEvent.TOOL_TYPE_STYLUS, MotionEvent.TOOL_TYPE_ERASER -> "stylus"
                MotionEvent.TOOL_TYPE_FINGER -> "finger"
                else -> "mouse"
            }
            if (includeHistory) {
                for (h in 0 until event.historySize) {
                    out.put(sampleJson(event, idx, h, "move", device))
                }
            }
            out.put(sampleJson(event, idx, -1, finalKind, device))
            PluginHost.emit(PLUGIN_ID, "samples", mapOf("id" to id, "samples" to out))
        }

        private fun sampleJson(e: MotionEvent, idx: Int, history: Int, kind: String, device: String): JSONObject {
            val x = if (history < 0) e.getX(idx) else e.getHistoricalX(idx, history)
            val y = if (history < 0) e.getY(idx) else e.getHistoricalY(idx, history)
            val time = if (history < 0) e.eventTime else e.getHistoricalEventTime(history)
            val pressure = if (history < 0) e.getPressure(idx) else e.getHistoricalPressure(idx, history)
            val tilt = if (history < 0) e.getAxisValue(MotionEvent.AXIS_TILT, idx)
            else e.getHistoricalAxisValue(MotionEvent.AXIS_TILT, idx, history)
            val orientation = if (history < 0) e.getAxisValue(MotionEvent.AXIS_ORIENTATION, idx)
            else e.getHistoricalAxisValue(MotionEvent.AXIS_ORIENTATION, idx, history)
            // Match mygo's SurfaceWindow.kt W3C Pointer Events tilt convention.
            val lean = sin(tilt)
            val tiltX = Math.toDegrees(atan2(-sin(orientation) * lean, cos(tilt)).toDouble()).roundToInt()
            val tiltY = Math.toDegrees(atan2(cos(orientation) * lean, cos(tilt)).toDouble()).roundToInt()
            val cw = if (history < 0) e.getTouchMajor(idx) else e.getHistoricalTouchMajor(idx, history)
            val ch = if (history < 0) e.getTouchMinor(idx) else e.getHistoricalTouchMinor(idx, history)
            return JSONObject()
                .put("kind", kind)
                .put("device", device)
                .put("x", (x / density).toDouble())
                .put("y", (y / density).toDouble())
                .put("time", time.toDouble())
                .put("pressure", pressure.toDouble().coerceIn(0.0, 1.0))
                .put("pressureKnown", device == "stylus")
                .put("tiltX", tiltX.toDouble())
                .put("tiltY", tiltY.toDouble())
                .put("contactWidth", (cw / density).toDouble())
                .put("contactHeight", (ch / density).toDouble())
        }

        fun dispose() {
            disposed = true
            clearFinished()
            wetView.removeFinishedStrokesListener(finishedListener)
        }
    }

    private val holders = HashMap<Long, Holder>()

    init {
        PluginHost.registerView(VIEW_TYPE) { context, id, args ->
            val holder = Holder(id, context)
            holder.updateBrush(args)
            holders[id] = holder
            holder.container
        }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val id = args.optLong("id")
        val h = holders[id]
        if (h == null) {
            reply.failure(PluginFailure("NoView", "no wet ink view $id"))
            return
        }
        when (method) {
            "setBrush" -> {
                h.updateBrush(args)
                reply.success(null)
            }
            "clearFinished" -> {
                h.clearFinished()
                reply.success(null)
            }
            "cancel" -> {
                h.cancelFromGo()
                reply.success(null)
            }
            "dispose" -> {
                holders.remove(id)
                h.dispose()
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("UnknownMethod", method))
        }
    }
}
