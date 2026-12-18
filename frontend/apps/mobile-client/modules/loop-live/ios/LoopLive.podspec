Pod::Spec.new do |s|
  s.name           = 'LoopLive'
  s.version        = '0.0.0'
  s.summary        = 'Go LIVE from the iPhone camera with the Loop look (ADR 0049)'
  s.description    = 'Camera, look shader, VideoToolbox and AAC encoding, and an RTMP(S) publisher.'
  s.author         = 'Loop'
  s.homepage       = 'https://github.com/benjiPro-Bayou/loop-media'
  s.license        = { :type => 'UNLICENSED' }
  s.platforms      = { :ios => '15.1' }
  s.source         = { :git => '' }
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.frameworks     = 'AVFoundation', 'CoreMedia', 'CoreVideo', 'OpenGLES', 'VideoToolbox', 'Network'
  s.pod_target_xcconfig = { 'GCC_PREPROCESSOR_DEFINITIONS' => 'GLES_SILENCE_DEPRECATION=1' }
  s.source_files   = '**/*.swift'
end
