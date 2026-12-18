package expo.modules.loopbilling

import com.android.billingclient.api.BillingClient
import com.android.billingclient.api.BillingClientStateListener
import com.android.billingclient.api.BillingFlowParams
import com.android.billingclient.api.BillingResult
import com.android.billingclient.api.PendingPurchasesParams
import com.android.billingclient.api.ProductDetails
import com.android.billingclient.api.Purchase
import com.android.billingclient.api.PurchasesUpdatedListener
import com.android.billingclient.api.QueryProductDetailsParams
import com.android.billingclient.api.QueryPurchasesParams
import expo.modules.kotlin.Promise
import expo.modules.kotlin.exception.CodedException
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * Google Play Billing for coin packs (ADR 0051). The app only buys: it
 * never consumes or acknowledges. It sends each purchase token to Loop,
 * which checks the purchase with Google, credits the coins once and
 * consumes it. A purchase Loop never sees is refunded by Google after
 * three days.
 */
class LoopBillingModule : Module() {
  private var client: BillingClient? = null
  private val details = HashMap<String, ProductDetails>()
  private var buying: Promise? = null

  private val onPurchases = PurchasesUpdatedListener { result, purchases ->
    val p = buying ?: return@PurchasesUpdatedListener
    buying = null
    when (result.responseCode) {
      BillingClient.BillingResponseCode.OK ->
        p.resolve(purchases?.firstOrNull()?.let { toMap(it) })
      BillingClient.BillingResponseCode.USER_CANCELED -> p.resolve(null)
      BillingClient.BillingResponseCode.ITEM_ALREADY_OWNED ->
        p.reject(CodedException("ALREADY_OWNED", "An earlier purchase of this pack is still being added", null))
      else -> p.reject(CodedException("BILLING_${result.responseCode}", result.debugMessage, null))
    }
  }

  private fun toMap(p: Purchase): Map<String, Any?> = mapOf(
    "token" to p.purchaseToken,
    "productId" to p.products.firstOrNull(),
    "pending" to (p.purchaseState == Purchase.PurchaseState.PENDING),
  )

  /** Runs block once Play is connected, or fails promise. */
  private fun connected(promise: Promise, block: (BillingClient) -> Unit) {
    val c = client ?: run {
      val ctx = appContext.reactContext ?: return promise.reject(CodedException("NO_CONTEXT", "No Android context", null))
      BillingClient.newBuilder(ctx)
        .setListener(onPurchases)
        .enablePendingPurchases(PendingPurchasesParams.newBuilder().enableOneTimeProducts().build())
        .build()
        .also { client = it }
    }
    if (c.isReady) return block(c)
    c.startConnection(object : BillingClientStateListener {
      override fun onBillingSetupFinished(result: BillingResult) {
        if (result.responseCode == BillingClient.BillingResponseCode.OK) block(c)
        else promise.reject(CodedException("BILLING_UNAVAILABLE", result.debugMessage, null))
      }
      override fun onBillingServiceDisconnected() {}
    })
  }

  override fun definition() = ModuleDefinition {
    Name("LoopBilling")

    OnDestroy {
      client?.endConnection()
      client = null
    }

    /** Local prices of products Play sells, by product id; unknown ids are left out. */
    AsyncFunction("prices") { ids: List<String>, promise: Promise ->
      connected(promise) { c ->
        val products = ids.map {
          QueryProductDetailsParams.Product.newBuilder().setProductId(it).setProductType(BillingClient.ProductType.INAPP).build()
        }
        c.queryProductDetailsAsync(QueryProductDetailsParams.newBuilder().setProductList(products).build()) { result, found ->
          if (result.responseCode != BillingClient.BillingResponseCode.OK) {
            promise.reject(CodedException("BILLING_${result.responseCode}", result.debugMessage, null))
            return@queryProductDetailsAsync
          }
          val out = HashMap<String, String>()
          for (d in found.productDetailsList) {
            details[d.productId] = d
            d.oneTimePurchaseOfferDetails?.formattedPrice?.let { out[d.productId] = it }
          }
          promise.resolve(out)
        }
      }
    }

    /** Opens Play's purchase sheet. Resolves to the purchase, or null if the user backed out. */
    AsyncFunction("buy") { productId: String, accountId: String, promise: Promise ->
      val activity = appContext.currentActivity ?: return@AsyncFunction promise.reject(CodedException("NO_ACTIVITY", "No activity", null))
      val d = details[productId] ?: return@AsyncFunction promise.reject(CodedException("UNKNOWN_PRODUCT", "Load prices first", null))
      if (buying != null) return@AsyncFunction promise.reject(CodedException("BUSY", "A purchase is already open", null))
      connected(promise) { c ->
        buying = promise
        val params = BillingFlowParams.newBuilder()
          .setProductDetailsParamsList(listOf(BillingFlowParams.ProductDetailsParams.newBuilder().setProductDetails(d).build()))
          .setObfuscatedAccountId(accountId)
          .build()
        val result = c.launchBillingFlow(activity, params)
        if (result.responseCode != BillingClient.BillingResponseCode.OK) {
          buying = null
          promise.reject(CodedException("BILLING_${result.responseCode}", result.debugMessage, null))
        }
      }
    }

    /** Purchases Play still holds unconsumed (to hand to Loop again after a crash or a pending payment). */
    AsyncFunction("owned") { promise: Promise ->
      connected(promise) { c ->
        c.queryPurchasesAsync(QueryPurchasesParams.newBuilder().setProductType(BillingClient.ProductType.INAPP).build()) { result, list ->
          if (result.responseCode != BillingClient.BillingResponseCode.OK) {
            promise.reject(CodedException("BILLING_${result.responseCode}", result.debugMessage, null))
          } else {
            promise.resolve(list.map { toMap(it) })
          }
        }
      }
    }
  }
}
