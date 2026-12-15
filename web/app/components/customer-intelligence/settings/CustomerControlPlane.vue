<script setup lang="ts">
import CustomerDataControlPlane from '~/components/customer-intelligence/settings/CustomerDataControlPlane.vue'
import { useCustomerControlPlane } from '~/composables/customer-intelligence/useCustomerControlPlane'

const control = useCustomerControlPlane()
</script>

<template>
  <CustomerDataControlPlane :control="control" />
</template>
