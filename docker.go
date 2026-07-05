package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/moby/moby/api/types/network"
	dockerClient "github.com/moby/moby/client"
)

// RedeployContainer pulls the latest image, stops and removes the existing
// container, then recreates it with the same configuration and starts it.
func RedeployContainer(ctx context.Context, image, containerName string) error {
	cli, err := dockerClient.New(dockerClient.FromEnv)
	if err != nil {
		return fmt.Errorf("create docker client: %w", err)
	}
	defer cli.Close()

	// Negotiate API version against the running daemon.
	if _, err := cli.Ping(ctx, dockerClient.PingOptions{NegotiateAPIVersion: true}); err != nil {
		log.Printf("warning: ping failed, will negotiate on first call: %v", err)
	}

	if err := pullImage(ctx, cli, image); err != nil {
		return fmt.Errorf("pull image: %w", err)
	}

	result, err := cli.ContainerInspect(ctx, containerName, dockerClient.ContainerInspectOptions{})
	if err != nil {
		return fmt.Errorf("inspect container %q: %w", containerName, err)
	}
	info := &result.Container

	if info.State != nil && info.State.Running {
		timeoutSecs := 30
		_, err := cli.ContainerStop(ctx, containerName, dockerClient.ContainerStopOptions{
			Timeout: &timeoutSecs,
		})
		if err != nil {
			return fmt.Errorf("stop container %q: %w", containerName, err)
		}
		log.Printf("stopped container %s", containerName)
	}

	_, err = cli.ContainerRemove(ctx, containerName, dockerClient.ContainerRemoveOptions{Force: true})
	if err != nil {
		return fmt.Errorf("remove container %q: %w", containerName, err)
	}
	log.Printf("removed container %s", containerName)

	// Rebuild networking config from inspected endpoints.
	netConfig := &network.NetworkingConfig{
		EndpointsConfig: make(map[string]*network.EndpointSettings),
	}
	if info.NetworkSettings != nil {
		for netName, ep := range info.NetworkSettings.Networks {
			netConfig.EndpointsConfig[netName] = ep
		}
	}

	// Update the image reference so the new image is used.
	cfg := info.Config
	cfg.Image = image

	created, err := cli.ContainerCreate(ctx, dockerClient.ContainerCreateOptions{
		Config:           cfg,
		HostConfig:       info.HostConfig,
		NetworkingConfig: netConfig,
		Name:             containerName,
	})
	if err != nil {
		return fmt.Errorf("create container %q: %w", containerName, err)
	}
	log.Printf("created container %s (id=%s)", containerName, created.ID)

	_, err = cli.ContainerStart(ctx, created.ID, dockerClient.ContainerStartOptions{})
	if err != nil {
		return fmt.Errorf("start container %q: %w", containerName, err)
	}
	log.Printf("started container %s", containerName)

	return nil
}

func pullImage(ctx context.Context, cli *dockerClient.Client, image string) error {
	log.Printf("pulling image %s", image)

	start := time.Now()

	rc, err := cli.ImagePull(ctx, image, dockerClient.ImagePullOptions{})
	if err != nil {
		return err
	}
	defer rc.Close()

	// Drain the response stream so the pull completes fully before we proceed.
	if _, err := io.ReadAll(rc); err != nil {
		return fmt.Errorf("read pull response: %w", err)
	}

	log.Printf("pulled image %s in %s", image, time.Since(start).Round(time.Millisecond))

	return nil
}
