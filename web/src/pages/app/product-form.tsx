import { useParams } from "react-router";
import { ProductDelete } from "@/components/product-delete";
import { ProductForm } from "@/components/product-form";
import { featuresOf, termsFor } from "@/lib/features";
import { PageHeader } from "@/components/ui";
import { profileOf } from "@/lib/business-types";
import { parseVariantOptions, valuesOfLabel } from "@/lib/variants";
import { optionGroupSummaries, type OptionGroupData } from "@/lib/option-summary";
import { WithPage, useTitle } from "@/runtime/page";
import { useUser } from "@/pages/app/shell";

// Padanan app/(app)/products/new dan products/[id].
/* eslint-disable @typescript-eslint/no-explicit-any */
type Data = { categories: { id: string; name: string }[]; groups: OptionGroupData[]; imageUploadEnabled: boolean; product: any; variants?: any[]; selectedGroups?: string[] };

function newProductDefaults(businessType: string) {
  const productType = profileOf(businessType).defaultProductType;
  if (businessType === "LAUNDRY") return { productType, unit: "kg", decimalStock: true };
  return { productType, unit: productType === "SERVICE" ? "jasa" : "pcs" };
}

export function NewProductPage() {
  useTitle("Tambah produk");
  const user = useUser();
  return (
    <WithPage<Data> name="product-form">
      {(d) => (
        <>
          <PageHeader title={termsFor(user.businessType).productNew} />
          <ProductForm features={featuresOf(user as never)} initial={{ ...newProductDefaults(user.businessType), ...(user.businessType === "APOTEK" ? { drugClass: "" } : {}) }} categories={d.categories.map((c) => c.name)} imageUploadEnabled={d.imageUploadEnabled} optionGroups={optionGroupSummaries(d.groups)} />
        </>
      )}
    </WithPage>
  );
}

export function EditProductPage() {
  useTitle("Ubah produk");
  const user = useUser();
  const { id = "" } = useParams();
  return (
    <WithPage<Data> name="product-form" query={`id=${encodeURIComponent(id)}`}>
      {(d) => {
        const product = d.product;
        const attrs = parseVariantOptions(product.variantOptions);
        const order = (vals: string[]) => vals.map((v, i) => attrs[i]?.values.indexOf(v) ?? 0);
        const variantRows = (d.variants ?? [])
          .map((v) => ({ id: v.id, values: valuesOfLabel(v.variantLabel), sku: v.sku, barcode: v.barcode ?? "", price: v.price, memberPrice: v.memberPrice, wholesalePrice: v.wholesalePrice, cost: v.cost, stock: 0, existingStock: v.stock, active: v.active }))
          .filter((r) => r.values.length === attrs.length)
          .sort((a, b) => {
            const x = order(a.values), y = order(b.values);
            for (let i = 0; i < x.length; i++) if (x[i] !== y[i]) return x[i] - y[i];
            return 0;
          });
        const current = d.categories.find((c) => c.id === product.categoryId)?.name;
        return (
          <>
            <PageHeader title={product.name}>
              <ProductDelete id={product.id} name={product.name} variants={variantRows.length} after="/products" />
            </PageHeader>
            <ProductForm
              key={product.id}
              features={featuresOf(user as never)}
              categories={d.categories.map((c) => c.name)}
              imageUploadEnabled={d.imageUploadEnabled}
              variantAttrs={attrs}
              variantRows={variantRows}
              optionGroups={optionGroupSummaries(d.groups)}
              selectedGroups={d.selectedGroups ?? []}
              initial={{
                imageUrl: product.imageUrl, id: product.id, sku: product.sku, name: product.name, category: current, barcode: product.barcode, description: product.description,
                productType: product.productType, unit: product.unit, memberPrice: product.memberPrice, wholesalePrice: product.wholesalePrice, decimalStock: product.decimalStock, ...(user.businessType === "APOTEK" || product.drugClass ? { drugClass: product.drugClass ?? "" } : {}),
                units: product.units, price: product.price, cost: product.cost, minStock: product.minStock, active: product.active,
              }}
            />
          </>
        );
      }}
    </WithPage>
  );
}
