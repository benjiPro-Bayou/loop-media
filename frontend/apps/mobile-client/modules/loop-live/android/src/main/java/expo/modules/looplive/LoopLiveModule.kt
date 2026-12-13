package expo.modules.looplive

import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import expo.modules.kotlin.records.Field
import expo.modules.kotlin.records.Record

/** A look for the LIVE encoder, as liveLook() in src/lib/lookShader.ts builds it. */
class LiveLookRecord : Record {
  @Field var glsl: String = ""
  @Field var names: List<String> = emptyList()
  @Field var sizes: List<Int> = emptyList()
  @Field var values: List<Double> = emptyList()
  @Field var slim: Boolean = false
}

/**
 * Go LIVE from the phone (ADR 0020 phase 2): the LoopLive view shows the
 * camera with the look and, once publish() is called, streams that same
 * picture to the RTMPS ingest. Android only; other platforms keep the
 * external-encoder flow.
 */
class LoopLiveModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("LoopLive")

    OnActivityEntersBackground { LoopLiveView.each { it.pipeline.setPaused(true) } }
    OnActivityEntersForeground { LoopLiveView.each { it.pipeline.setPaused(false) } }

    View(LoopLiveView::class) {
      Events("onStatus")

      Prop("facing") { view: LoopLiveView, facing: String? ->
        view.pipeline.setFacing(facing != "back")
      }

      Prop("muted") { view: LoopLiveView, muted: Boolean? ->
        view.pipeline.setMuted(muted == true)
      }

      Prop("look") { view: LoopLiveView, look: LiveLookRecord? ->
        view.pipeline.setLook(
          if (look == null || look.glsl.isEmpty()) {
            null
          } else {
            LivePipeline.Look(
              look.glsl,
              look.names.toTypedArray(),
              look.sizes.toIntArray(),
              FloatArray(look.values.size) { look.values[it].toFloat() },
              look.slim
            )
          }
        )
      }

      AsyncFunction("publish") { view: LoopLiveView, url: String, key: String ->
        view.pipeline.publish(url, key)
      }

      AsyncFunction("stop") { view: LoopLiveView ->
        view.pipeline.stopPublishing()
      }

      OnViewDestroys { view -> view.release() }
    }
  }
}
