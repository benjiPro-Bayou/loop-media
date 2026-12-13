package expo.modules.looplive

import android.content.Context
import android.graphics.SurfaceTexture
import android.view.Surface
import android.view.TextureView
import expo.modules.kotlin.AppContext
import expo.modules.kotlin.viewevent.EventDispatcher
import expo.modules.kotlin.views.ExpoView
import java.util.Collections
import java.util.WeakHashMap

/** The LIVE camera on screen: a TextureView the pipeline draws the look into. */
class LoopLiveView(context: Context, appContext: AppContext) :
  ExpoView(context, appContext), TextureView.SurfaceTextureListener, LivePipeline.Events {

  override val shouldUseAndroidLayout = true

  private val onStatus by EventDispatcher<Map<String, Any>>()
  val pipeline = LivePipeline(context, this)
  private val texture = TextureView(context)
  private var surface: Surface? = null

  init {
    texture.surfaceTextureListener = this
    addView(texture, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
    views.add(this)
  }

  fun release() {
    views.remove(this)
    pipeline.release()
  }

  override fun onSurfaceTextureAvailable(st: SurfaceTexture, width: Int, height: Int) {
    val s = Surface(st)
    surface = s
    pipeline.setPreview(s, width, height)
  }

  override fun onSurfaceTextureSizeChanged(st: SurfaceTexture, width: Int, height: Int) {
    surface?.let { pipeline.setPreview(it, width, height) }
  }

  override fun onSurfaceTextureDestroyed(st: SurfaceTexture): Boolean {
    pipeline.setPreview(null, 0, 0)
    surface?.release()
    surface = null
    return true
  }

  override fun onSurfaceTextureUpdated(st: SurfaceTexture) = Unit

  override fun onState(state: String, detail: String?) {
    post { onStatus(mapOf("state" to state, "detail" to (detail ?: ""))) }
  }

  companion object {
    private val views: MutableSet<LoopLiveView> = Collections.synchronizedSet(Collections.newSetFromMap(WeakHashMap<LoopLiveView, Boolean>()))

    fun each(body: (LoopLiveView) -> Unit) {
      synchronized(views) { views.toList() }.forEach(body)
    }
  }
}
