import ExpoModulesCore
import UIKit

/// The LoopLive view on iPhone: shows the pipeline's picture (look
/// included) and reports its state as onStatus, like LoopLiveView.kt.
final class LoopLiveView: ExpoView, LivePipelineEvents {
  let onStatus = EventDispatcher()
  let pipeline = LivePipeline()

  required init(appContext: AppContext? = nil) {
    super.init(appContext: appContext)
    clipsToBounds = true
    backgroundColor = .black
    layer.addSublayer(pipeline.displayLayer)
    pipeline.events = self
    LoopLiveView.views.add(self)
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    pipeline.displayLayer.frame = bounds
  }

  deinit {
    pipeline.release()
  }

  func release() {
    LoopLiveView.views.remove(self)
    pipeline.release()
  }

  func onState(_ state: String, _ detail: String?) {
    DispatchQueue.main.async { self.onStatus(["state": state, "detail": detail ?? ""]) }
  }

  static let views = NSHashTable<LoopLiveView>.weakObjects()
}
