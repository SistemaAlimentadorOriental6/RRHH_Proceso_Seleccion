<script lang="ts">
  // Bloque gris con brillo; mismo look que los esqueletos de las vacantes en vivo.
  let { ancho = "100%", alto = "11px", radio = "8px" }: { ancho?: string; alto?: string; radio?: string } = $props();
</script>

<span class="esqueleto" style:width={ancho} style:height={alto} style:border-radius={radio} aria-hidden="true"></span>

<style>
  .esqueleto {
    display: block;
    flex-shrink: 0;
    background: linear-gradient(90deg, #e6ece8 25%, #f4f8f5 50%, #e6ece8 75%);
    background-size: 200% 100%;
    animation: brillo-esqueleto 1.3s linear infinite;
  }

  @keyframes brillo-esqueleto {
    to {
      background-position: -200% 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .esqueleto {
      animation: none;
    }
  }
</style>
