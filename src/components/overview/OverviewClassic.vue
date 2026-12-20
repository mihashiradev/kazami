<script setup>
import FleetSummary from '@/components/widgets/FleetSummary.vue'
import RecentEvents from '@/components/widgets/RecentEvents.vue'
import HostMetricsWidget from '@/components/widgets/HostMetricsWidget.vue'
import AlertsCard from '@/components/widgets/AlertsCard.vue'
import ContainersCard from '@/components/widgets/ContainersCard.vue'
import ChannelsCard from '@/components/widgets/ChannelsCard.vue'
import SourcesCard from '@/components/widgets/SourcesCard.vue'
import ProjectSection from '@/components/widgets/ProjectSection.vue'

// Classic Overview: a fixed set of cards
</script>

<template>
  <div class="classic">
    <div class="grid grid--intro">
      <FleetSummary />
      <RecentEvents />
    </div>

    <div class="grid grid--main">
      <HostMetricsWidget />
      <AlertsCard />
    </div>

    <div class="grid grid--three">
      <ContainersCard />
      <ChannelsCard />
      <SourcesCard />
    </div>

    <ProjectSection class="classic__section" />
  </div>
</template>

<style scoped>
.classic {
  container-type: inline-size;
}

.grid {
  display: grid;
  gap: 12px;
  margin-bottom: 12px;
}

.grid--intro {
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
  gap: 24px;
  align-items: center;
  margin-bottom: 32px;
}

.grid--main {
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
}

.grid--three {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.grid--three > * {
  min-height: 230px;
}

@container (min-width: 1500px) {
  .grid {
    gap: 16px;
    margin-bottom: 16px;
  }
  .grid--intro {
    gap: 32px;
  }
}

.classic__section {
  margin-top: 52px;
}

@container (max-width: 940px) {
  .grid--intro,
  .grid--main {
    grid-template-columns: minmax(0, 1fr);
  }
  .grid--intro {
    gap: 20px;
  }
  .grid--three {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .grid--three > :last-child {
    grid-column: 1 / -1;
  }
}

@container (max-width: 600px) {
  .grid--three {
    grid-template-columns: minmax(0, 1fr);
  }
  .grid--three > * {
    min-height: 0;
  }
  .classic__section {
    margin-top: 36px;
  }
}
</style>
