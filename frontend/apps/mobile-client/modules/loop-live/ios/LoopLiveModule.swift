import ExpoModulesCore

/// A look for the LIVE encoder, as liveLook() in src/lib/lookShader.ts builds it.
struct LiveLookRecord: Record {
  @Field var glsl: String = ""
  @Field var names: [String] = []
  @Field var sizes: [Int] = []
  @Field var values: [Double] = []
  @Field var slim: Bool = false
}

/// Go LIVE from the phone (ADR 0040, iPhone: ADR 0049): the LoopLive view
/// shows the camera with the look and, once publish() is called, streams
/// that picture to the RTMP(S) ingest. Same API as LoopLiveModule.kt.
public class LoopLiveModule: Module {
  public func definition() -> ModuleDefinition {
    Name("LoopLive")

    OnAppEntersBackground {
      LoopLiveView.views.allObjects.forEach { $0.pipeline.setPaused(true) }
    }
    OnAppEntersForeground {
      LoopLiveView.views.allObjects.forEach { $0.pipeline.setPaused(false) }
    }

    View(LoopLiveView.self) {
      Events("onStatus")

      Prop("facing") { (view: LoopLiveView, facing: String?) in
        view.pipeline.setFacing(front: facing != "back")
      }

      Prop("muted") { (view: LoopLiveView, muted: Bool?) in
        view.pipeline.setMuted(muted == true)
      }

      Prop("look") { (view: LoopLiveView, look: LiveLookRecord?) in
        // Face slimming needs face positions; the iPhone does not track
        // faces yet, so the shader runs with none (no slimming).
        guard let l = look, !l.glsl.isEmpty else {
          view.pipeline.setLook(nil)
          return
        }
        view.pipeline.setLook(LivePipeline.Look(glsl: l.glsl, names: l.names, sizes: l.sizes, values: l.values.map { Float($0) }))
      }

      AsyncFunction("publish") { (view: LoopLiveView, url: String, key: String) in
        view.pipeline.publish(url: url, key: key)
      }

      AsyncFunction("stop") { (view: LoopLiveView) in
        view.pipeline.stopPublishing()
      }

    }
  }
}
