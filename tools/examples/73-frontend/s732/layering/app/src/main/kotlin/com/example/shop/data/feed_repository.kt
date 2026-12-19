package com.example.shop.data

import com.example.shop.domain.FeedRepository
import com.example.shop.domain.Post
import okhttp3.OkHttpClient

// data 层：可以依赖 domain（实现接口）和 platform，不许反过来
class RemoteFeedRepository(private val http: OkHttpClient) : FeedRepository {
    override fun page(page: Int): List<Post> = emptyList()
}
