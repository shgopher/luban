import { View, Text, Button } from '@tarojs/components';
import { useState } from 'react';
import domain from '../../shared/domain-logic';

export default function Index() {
  const [summary, setSummary] = useState('点一下按钮，跑一遍共享的校验器');
  const run = () => {
    const order = {
      orderId: 'ORD-1', userId: 1, skuId: 'SKU-1', skuName: '耳机', quantity: 1,
      unitPrice: 100, totalAmount: 100, discountAmount: 0, payAmount: 100, currency: 'CNY',
      status: 'created', createdAt: 1766100000000, paidAt: 0, shippedAt: 0, receiverName: '张三',
      receiverPhone: '13800138000', province: '河南省', city: '洛阳市', district: '涧西区',
      street: '建设路 1 号', zipCode: '471000', latitude: 34.6, longitude: 112.4, courier: '',
      trackingNo: '', warehouseId: 'WH-1', couponId: '', invoiceType: 'none', invoiceTitle: '',
      taxNo: '', remark: '', buyerNote: '', sellerNote: '', paymentMethod: 'wechat',
      transactionNo: '', refundReason: '', refundAmount: 0, afterSaleStatus: 'none', source: 'natural',
      deviceId: '', appVersion: '2.8.1', platform: 'miniapp', locale: 'zh-CN', timezone: 'Asia/Shanghai',
      marketingTag: '', priority: 3, isGift: false, weightKg: 0.3, volumeM3: 0.01, insuranceFee: 0,
      freightFee: 0, pointsUsed: 0, pointsEarned: 0, memberLevel: 2, couponCode: '', promotionId: '',
      campaignName: '', storeId: '', storeName: '', pickupCode: '', deliveryType: 'express',
      expectDeliveryAt: 0, actualDeliveryAt: 0, cancelReason: '', cancelledBy: '', closedAt: 0,
      operatorId: 1, reviewerId: 1, reviewStatus: '', reviewNote: '', logisticsCompanyCode: '',
      packageCount: 1, packageNo: '', signStatus: '', signedAt: 0, returnStatus: '',
      returnTrackingNo: '', exchangeFlag: false, urgentFlag: false, customsNo: '',
      crossBorderFlag: false, bondedWarehouse: '', taxRate: 13, afterSaleId: '', invoiceEmail: '',
      channel: 'mini',
    };
    const errors = domain.validateOrder(order);
    setSummary(`校验器 ${domain.VALIDATORS.length} 个，错误 ${errors.length} 条；金额 ${domain.FORMATTERS.formatMoney(order.payAmount)}；可支付=${domain.canTransition(order.status, 'paid')}`);
  };
  return (
    <View className='index'>
      <Text>{summary}</Text>
      <Button onClick={run}>跑共享逻辑</Button>
    </View>
  );
}