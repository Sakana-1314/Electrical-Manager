const { decorateStock } = require('../../utils/inventory');
const { getMessages, t } = require('../../utils/i18n');

Component({
  properties: {
    material: {
      type: Object,
      value: null,
      observer(material) {
        this.updateDisplayMaterial(material);
      },
    },
  },

  data: {
    displayMaterial: null,
    i18n: getMessages(),
  },

  methods: {
    updateDisplayMaterial(material) {
      if (!material) {
        this.setData({ displayMaterial: null });
        return;
      }
      const policy = material.replenishment_policy;
      const minimumQty =
        material.minimum_qty !== undefined && material.minimum_qty !== null
          ? material.minimum_qty
          : policy && policy.enabled
            ? policy.minimum_qty
            : null;
      this.setData({
        displayMaterial: {
          ...decorateStock(material),
          minimum_stock_label:
            minimumQty === null
              ? ''
              : t('minimumStock', {
                  quantity: minimumQty,
                  unit: material.unit_name,
                }),
        },
      });
    },
  },
});
